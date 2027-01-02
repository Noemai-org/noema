package db_test

// REC-07 (REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12, INV-21; the Founder's ruling of 28 Dec 2026): a finding that a verified correction voided is kept, never deleted. The result row
// stores how many findings a run voided (`anchor_voided`), beside the findings it still halts on; the table stays append-only for everyone, and the writer's one privilege is still INSERT. Every value is SYNTHETIC.

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const insertVoided = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_voided, newest_anchor_seq, newest_anchor_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

// The column: a whole number, never null, none by default.
func TestTheResultRowHasAVoidedCountThatIsNeverNullAndNoneByDefault(t *testing.T) {
	admin, dsn := migratedDSN(t)
	var typ, nullable, def string
	if err := admin.QueryRow(ctx(t), `SELECT data_type, is_nullable, coalesce(column_default, '') FROM information_schema.columns WHERE table_name = 'record_verification_result' AND column_name = 'anchor_voided'`).Scan(&typ, &nullable, &def); err != nil {
		t.Fatalf("the column anchor_voided: %v", err)
	}
	if typ != "integer" || nullable != "NO" || def != "0" {
		t.Fatalf("anchor_voided is %s, nullable %s, default %q; want integer, NOT NULL, default 0", typ, nullable, def)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	at := stampOf()
	if _, err := wr.Exec(ctx(t), insertResult, "ten_a", at, "OK", 1, "OK", 1, 0, int64(1), at); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT anchor_voided FROM record_verification_result`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a row that names no voided count has %d (%v), want 0", n, err)
	}
	if _, err := wr.Exec(ctx(t), insertVoided, "ten_a", at, "OK", 1, "OK", 1, 0, nil, int64(1), at); err == nil {
		t.Error("a NULL voided count was accepted")
	}
}

// The count is a part of the anchors the run read, and only of a run that read some: a voided anchor was read, found and corrected, so it is among the anchors checked, and it is not among the findings.
func TestTheVoidedCountIsAPartOfTheAnchorsReadAndOnlyOfAResultThatReadSome(t *testing.T) {
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	at := stampOf()
	seq := int64(2)
	good := [][]any{
		{"ten_a", at, "OK", 3, "OK", 1, 0, 1, &seq, at},       // the only anchor was wrong and was voided: it is read, and nothing halts
		{"ten_a", at, "OK", 3, "OK", 3, 0, 2, &seq, at},       // two of three
		{"ten_a", at, "OK", 3, "FINDINGS", 3, 1, 1, &seq, at}, // one voided, one still a finding
		{"ten_a", at, "OK", 3, "FINDINGS", 2, 1, 0, &seq, at}, // none voided
	}
	for i, args := range good {
		if _, err := wr.Exec(ctx(t), insertVoided, args...); err != nil {
			t.Errorf("good row %d refused: %v", i, err)
		}
	}
	bad := map[string][]any{
		"more voided than anchors read":   {"ten_a", at, "OK", 3, "OK", 1, 0, 2, &seq, at},
		"a negative voided count":         {"ten_a", at, "OK", 3, "OK", 1, 0, -1, &seq, at},
		"voided on a result with no read": {"ten_a", at, "OK", 3, "NO_ANCHORS", 0, 0, 1, nil, nil},
		"voided on NOT_CHECKED":           {"ten_a", at, "OK", 3, "NOT_CHECKED", 0, 0, 1, nil, nil},
		"voided on an ERROR result":       {"ten_a", at, "OK", 3, "ERROR", 0, 0, 1, nil, nil},
	}
	for name, args := range bad {
		if _, err := wr.Exec(ctx(t), insertVoided, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM record_verification_result`).Scan(&n); err != nil || n != len(good) {
		t.Fatalf("%d rows (%v), want the %d good ones", n, err, len(good))
	}
}

// A voided finding is never deleted from the Record (the Founder's ruling of 28 Dec 2026): once a row says a run voided something, no login, the administrator included, can change the count, remove the row or
// empty the table, and the verifier's own login cannot write one.
func TestAVoidedFindingIsNeverDeletedOrUnmarkedByAnyone(t *testing.T) {
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	ver := testpg.VerifierLogin(t, admin, dsn)
	at := stampOf()
	if _, err := wr.Exec(ctx(t), insertVoided, "ten_a", at, "OK", 3, "OK", 1, 0, 1, int64(2), at); err != nil {
		t.Fatal(err)
	}
	if _, err := ver.Exec(ctx(t), insertVoided, "ten_a", at, "OK", 3, "OK", 1, 0, 1, int64(2), at); err == nil {
		t.Error("the verification login wrote a result of its own making (a forged voided count)")
	}
	for _, q := range []string{
		`UPDATE record_verification_result SET anchor_voided = 0`,
		`UPDATE record_verification_result SET anchor_voided = anchor_voided + 1`,
		`DELETE FROM record_verification_result WHERE anchor_voided > 0`,
		`TRUNCATE record_verification_result`,
	} {
		for who, pool := range map[string]interface {
			Exec(c context.Context, sql string, args ...any) (pgconn.CommandTag, error)
		}{"the result writer": wr, "the verification login": ver, "the administrator": admin} {
			_, err := pool.Exec(ctx(t), q)
			if err == nil {
				t.Errorf("%s ran %q", who, q)
			}
			if who == "the administrator" && err != nil && !strings.Contains(err.Error(), "append-only") && !strings.Contains(err.Error(), "immutable") && !strings.Contains(err.Error(), "not allowed") && !strings.Contains(err.Error(), "reject") {
				t.Errorf("the administrator's %q failed for another reason (%v): the triggers must refuse it", q, err)
			}
		}
	}
	var n, voided int
	if err := admin.QueryRow(ctx(t), `SELECT count(*), coalesce(sum(anchor_voided), 0) FROM record_verification_result`).Scan(&n, &voided); err != nil || n != 1 || voided != 1 {
		t.Fatalf("after the attacks: %d rows, %d voided (%v); want the one row with its one voided finding", n, voided, err)
	}
}

// The reader sees the count, and the privileges did not widen: the verification login and a tenant's own trust login read it, and the writer still holds INSERT and nothing else (A2240).
func TestTheVoidedCountIsReadByTheVerifierAndTheTenantsTrustLoginAndTheWriterHoldsNothingNew(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx(t), insertVoided, id, stampOf(), "OK", 3, "OK", 2, 0, 1, int64(2), stampOf()); err != nil {
			t.Fatal(err)
		}
	}
	ver := testpg.VerifierLogin(t, admin, dsn)
	var n int
	if err := ver.QueryRow(ctx(t), `SELECT sum(anchor_voided) FROM record_verification_result`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("the verification login reads %d voided (%v), want 2", n, err)
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")
	if err := trust.QueryRow(ctx(t), `SELECT sum(anchor_voided) FROM record_verification_result`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("a tenant's trust login reads %d voided (%v), want its own 1", n, err)
	}
	var cols int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM information_schema.column_privileges WHERE grantee = 'record_verify_result' AND table_name = 'record_verification_result' AND column_name = 'anchor_voided' AND privilege_type <> 'INSERT'`).Scan(&cols); err != nil || cols != 0 {
		t.Fatalf("the writer holds %d privileges other than INSERT on anchor_voided (%v)", cols, err)
	}
	for _, priv := range []string{"SELECT", "UPDATE"} {
		var can bool
		if err := admin.QueryRow(ctx(t), `SELECT has_column_privilege('record_verify_result', 'public.record_verification_result', 'anchor_voided', $1)`, priv).Scan(&can); err != nil || can {
			t.Errorf("record_verify_result holds %s on anchor_voided (err %v)", priv, err)
		}
	}
	var ins bool
	if err := admin.QueryRow(ctx(t), `SELECT has_column_privilege('record_verify', 'public.record_verification_result', 'anchor_voided', 'INSERT')`).Scan(&ins); err != nil || ins {
		t.Errorf("record_verify holds INSERT on anchor_voided (err %v)", err)
	}
}
