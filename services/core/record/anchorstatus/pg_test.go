package anchorstatus_test

// REC-07 (REQ-AUD-007, REQ-SEC-004; INV-12): the status reads the newest stored result of a tenant through its own login, and a login sees only its own tenant's rows. Rows are
// planted by the administrator; every value is SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func tctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func plant(t *testing.T, admin *pgxpool.Pool, tenant string, verifiedAt time.Time, chainOutcome, anchorOutcome string, anchors int, newestSeq *int64, newestAt *time.Time) {
	t.Helper()
	findings := 0
	if anchorOutcome == "FINDINGS" {
		findings = 1
	}
	if _, err := admin.Exec(tctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
		VALUES ($1, $2, $3, 5, $4, $5, $6, $7, $8)`, tenant, verifiedAt, chainOutcome, anchorOutcome, anchors, findings, newestSeq, newestAt); err != nil {
		t.Fatal(err)
	}
}

func TestTheNewestStoredResultIsReadByInsertionOrderAndAnotherTenantsRowsAreNotSeen(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(tctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(tctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	newer := base.Add(-time.Hour)
	plant(t, admin, "ten_aa", base, "OK", "OK", 3, seq(30), &base)
	// A later row whose clock was behind: the insertion order, not the stamp, says which is newest.
	plant(t, admin, "ten_aa", newer, "OK", "FINDINGS", 4, nil, nil)
	plant(t, admin, "ten_bb", base, "OK", "OK", 9, seq(90), &base)

	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa")
	got, ok, err := anchorstatus.PGSource{DB: trust}.Latest(tctx(t), "ten_aa")
	if err != nil || !ok || got.AnchorOutcome != "FINDINGS" || got.Anchors != 4 || !got.VerifiedAt.Equal(newer) || got.NewestAt != nil || got.NewestSeq != nil {
		t.Fatalf("Latest(ten_aa) = %+v, %v, %v", got, ok, err)
	}
	// Wrong tenant: the login of ten_aa asks for ten_bb and finds nothing, whatever the query says (row-level security).
	if got, ok, err := (anchorstatus.PGSource{DB: trust}).Latest(tctx(t), "ten_bb"); err != nil || ok {
		t.Fatalf("Latest(ten_bb) as ten_aa's login = %+v, %v, %v: another tenant's result was visible", got, ok, err)
	}
	if _, ok, err := (anchorstatus.PGSource{DB: trust}).Latest(tctx(t), "ten_cc"); err != nil || ok {
		t.Fatalf("an unknown tenant: %v, %v", ok, err)
	}
	ver := testpg.VerifierLogin(t, admin, dsn)
	if got, ok, err := (anchorstatus.PGSource{DB: ver}).Latest(tctx(t), "ten_bb"); err != nil || !ok || got.Anchors != 9 || got.NewestSeq == nil || *got.NewestSeq != 90 {
		t.Fatalf("the verification login reads every tenant: %+v, %v, %v", got, ok, err)
	}
}

// A2240: the stored malformed count is read back, so a malformed-only result reads as malformed through the real source.
func TestTheStoredMalformedCountIsReadBack(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(tctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(tctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'A')`); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	if _, err := admin.Exec(tctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_malformed, newest_anchor_seq, newest_anchor_at)
		VALUES ('ten_aa', $1, 'OK', 5, 'FINDINGS', 3, 1, 1, 4, $1)`, at); err != nil {
		t.Fatal(err)
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa")
	got, ok, err := anchorstatus.PGSource{DB: trust}.Latest(tctx(t), "ten_aa")
	if err != nil || !ok || got.Findings != 1 || got.Malformed != 1 {
		t.Fatalf("Latest = %+v, %v, %v, want 1 finding, 1 malformed", got, ok, err)
	}
}

// REC-07 (migration 0239): the stored voided count is read back as stored, and a stored zero is a zero.
func TestTheStoredVoidedCountIsReadBack(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(tctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(tctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'A')`); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa")
	for _, want := range []int{2, 0} {
		if _, err := admin.Exec(tctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_voided, newest_anchor_seq, newest_anchor_at)
			VALUES ('ten_aa', $1, 'OK', 5, 'OK', 3, 0, $2, 4, $1)`, at, want); err != nil {
			t.Fatal(err)
		}
		got, ok, err := anchorstatus.PGSource{DB: trust}.Latest(tctx(t), "ten_aa")
		if err != nil || !ok || got.Voided == nil || *got.Voided != want {
			t.Fatalf("Latest = %+v, %v, %v, want voided %d", got, ok, err, want)
		}
	}
}
