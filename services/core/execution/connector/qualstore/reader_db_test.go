package qualstore_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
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
	provision := func(r contracts.ConnectorQualificationRecordV1, signer *sign.Signer) {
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
	other := t.TempDir()
	kp := filepath.Join(other, "qualification.hmac.1.key")
	if err := os.WriteFile(kp, []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(kp, 0o400); err != nil {
		t.Fatal(err)
	}
	foreign, err := sign.Load(other, 1)
	if err != nil {
		t.Fatal(err)
	}
	newest := record(contracts.ConnectorQualificationRecordV1TierA, "x-conn", "x.cmd")
	newest.QualifiedAt, newest.ValidUntil = "2026-12-05T09:30:00Z", "2026-12-05T11:30:00Z"
	provision(newest, foreign)
	if q, err := (&qualstore.Reader{Pool: execA, Verifier: v}).Qualification(deadline(t), "ten_a", "x-conn", "x.cmd"); err != nil || q != nil {
		t.Errorf("a newest record that does not verify: got %+v %v, want no qualification, with no fallback to the older record", q, err)
	}
}
