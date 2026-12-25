package qualstore_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

func TestMain(m *testing.M) { testpg.Main(m) }

// EXE-15 (REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-34; A1024; SYNTHETIC): the reader against the real table, as the tenant's own Execution login. Needs the CI database (pgsodium).

func TestTheExecutionLoginReadsTheNewestRecordOfItsTenantsCommandOnly(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(deadline(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(deadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	s, v := ring(t)
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	provision := func(r contracts.ConnectorQualificationRecordV1, signer *sealer) {
		t.Helper()
		raw, err := signer.Seal(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
			t.Fatalf("provision: %v", err)
		}
	}
	older := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	newer := record(contracts.ConnectorQualificationRecordV1TierB, "x-conn", "x.cmd")
	newer.QualifiedAt, newer.ValidUntil = "2026-12-05T09:00:00Z", "2026-12-05T11:00:00Z"
	provision(older, s)
	provision(newer, s)

	execA := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	q, err := (&qualstore.Reader{Pool: execA, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd")
	if err != nil || q == nil || q.Tier != connector.TierB {
		t.Fatalf("got %+v %v, want the newer record's tier B", q, err)
	}
	if q, err := (&qualstore.Reader{Pool: execA, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "y.cmd"); err != nil || q != nil {
		t.Errorf("another command: got %+v %v", q, err)
	}
	execB := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b")
	if q, err := (&qualstore.Reader{Pool: execB, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Errorf("another tenant's login read ten_a's record: %+v %v", q, err)
	}

	// a newest record signed by a key this deployment does not hold is no qualification, and the older, valid record does not stand in for it (A1024)
	fr := sigtest.NewRing(t, "qualstore-foreign", "qualification.ed25519.1")
	fs, err := sign.New(fr, fr.Public("qualification.ed25519.1"))
	if err != nil {
		t.Fatal(err)
	}
	newest := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	newest.QualifiedAt, newest.ValidUntil = "2026-12-05T09:30:00Z", "2026-12-05T11:30:00Z"
	provision(newest, &sealer{fs})
	if q, err := (&qualstore.Reader{Pool: execA, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Errorf("a newest record that does not verify: got %+v %v, want no qualification, with no fallback to the older record", q, err)
	}
}

// A2010: the table does not check signatures (migration 0050; 0013's check is for receipts and Record events), so an HMAC-signed row, the old form, is stored as it always was and the READER
// refuses it: the command has no qualification until it is posted again with a later qualified_at (the table is insert-only and the newest row is read).
func TestAnOldHMACRowIsNoQualificationUntilThePostIsRepeatedLater(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(deadline(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := admin.Exec(deadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'ten_a')`); err != nil {
		t.Fatal(err)
	}
	s, v := ring(t)
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	old := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	canon, err := qualsig.LegacyCanonical(old)
	if err != nil {
		t.Fatal(err)
	}
	old.Sig = contracts.CommonV1Sig{KeyId: "qualification.hmac.1", Value: crypto.Sign(make([]byte, 32), crypto.SigningMessage("noema/connector-qualification/v1", canon))}
	rawOld, err := old.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, rawOld); err != nil {
		t.Fatalf("the old form is stored as before: %v", err)
	}
	execA := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	rd := &qualstore.Reader{Pool: execA, Verifier: v}
	if q, err := rd.Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Fatalf("an old HMAC row became %+v (%v)", q, err)
	}
	// the same record posted again at the same qualified_at is refused by the table (insert-only): the repost is a fresh kit run
	raw, err := s.Seal(old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err == nil {
		t.Fatal("the table accepted a second record at the same qualified_at")
	}
	fresh := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	fresh.QualifiedAt, fresh.ValidUntil = "2026-12-05T09:00:00Z", "2026-12-05T11:00:00Z"
	raw, err = s.Seal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
		t.Fatal(err)
	}
	if q, err := rd.Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q == nil || q.Tier != connector.TierA {
		t.Fatalf("the reposted record: %+v (%v)", q, err)
	}
}
