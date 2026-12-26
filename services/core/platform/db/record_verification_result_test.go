package db_test

// REC-07 (REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12): record_verification_result keeps what the verifier found, append-only. The result writer (A2240; not the verifier) is the only
// writer and can write nothing else; a tenant's trust login reads its own rows and no other's; no other power touches the table. Every value is SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// stampOf is a fixed SYNTHETIC instant: tests read no wall clock.
func stampOf() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }

const insertResult = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

func TestTheVerificationLoginAppendsAResultForAnyTenantAndCanChangeNoneOfThem(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	ver := testpg.VerifierLogin(t, admin, dsn)
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := ver.Exec(ctx(t), insertResult, id, at, "OK", 5, "OK", 2, 0, int64(5), at); err == nil {
			t.Fatalf("the verification login (a reader) appended a result for %s: A2240 gives the append to a separate login", id)
		}
		if _, err := wr.Exec(ctx(t), insertResult, id, at, "OK", 5, "OK", 2, 0, int64(5), at); err != nil {
			t.Fatalf("the result writer could not append for %s: %v", id, err)
		}
	}
	for _, q := range []string{
		`UPDATE record_verification_result SET chain_outcome = 'OK'`,
		`DELETE FROM record_verification_result`,
		`TRUNCATE record_verification_result`,
	} {
		for who, pool := range map[string]interface {
			Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
		}{"the verification login": ver, "the result writer": wr} {
			if _, err := pool.Exec(ctx(t), q); err == nil {
				t.Errorf("%s ran %q", who, q)
			}
		}
		if _, err := admin.Exec(ctx(t), q); err == nil || !strings.Contains(err.Error(), "append-only") && !strings.Contains(err.Error(), "immutable") && !strings.Contains(err.Error(), "not allowed") && !strings.Contains(err.Error(), "reject") {
			t.Errorf("even the administrator ran %q (%v): the table is append-only", q, err)
		}
	}
	var n int
	if err := ver.QueryRow(ctx(t), `SELECT count(*) FROM record_verification_result`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("the verification login sees %d rows (%v), want both tenants' 2", n, err)
	}
}

func TestATenantsTrustLoginReadsItsOwnResultsOnlyAndWritesNone(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx(t), insertResult, id, stampOf(), "OK", 1, "OK", 1, 0, int64(1), stampOf()); err != nil {
			t.Fatal(err)
		}
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")
	rows, err := trust.Query(ctx(t), `SELECT tenant_id FROM record_verification_result`)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, id)
	}
	rows.Close()
	if len(seen) != 1 || seen[0] != "ten_a" {
		t.Fatalf("ten_a's trust login sees %v", seen)
	}
	if _, err := trust.Exec(ctx(t), insertResult, "ten_a", stampOf(), "OK", 1, "OK", 1, 0, int64(1), stampOf()); err == nil {
		t.Fatal("a trust login wrote a verification result")
	}
}

func TestNoOtherRoleHasAnyPrivilegeOnTheResultTable(t *testing.T) {
	pool := migrated(t)
	for _, role := range []string{"execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_append", "record_read", "evidence_verify"} {
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
			var can bool
			if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege($1, 'public.record_verification_result', $2)`, role, priv).Scan(&can); err != nil {
				t.Fatalf("%s %s: %v", role, priv, err)
			}
			if can {
				t.Errorf("%s holds %s on record_verification_result", role, priv)
			}
		}
	}
	for _, priv := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
		var can bool
		if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege('record_verify', 'public.record_verification_result', $1)`, priv).Scan(&can); err != nil || can {
			t.Errorf("record_verify holds %s on record_verification_result (err %v)", priv, err)
		}
	}
	for _, priv := range []string{"UPDATE", "DELETE", "TRUNCATE", "INSERT", "REFERENCES", "TRIGGER"} {
		var can bool
		if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege('trust_rw', 'public.record_verification_result', $1)`, priv).Scan(&can); err != nil || can {
			t.Errorf("trust_rw holds %s on record_verification_result (err %v)", priv, err)
		}
	}
}

func TestAResultThatIsNotWhatTheVerifierWritesIsRefusedByTheTable(t *testing.T) {
	admin, _ := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	seq := int64(3)
	neg := int64(-1)
	cases := map[string][]any{
		"an unknown tenant":                   {"ten_zz", at, "OK", 1, "OK", 1, 0, &seq, at},
		"an unknown chain outcome":            {"ten_a", at, "FINE", 1, "OK", 1, 0, &seq, at},
		"an unknown anchor outcome":           {"ten_a", at, "OK", 1, "FINE", 1, 0, &seq, at},
		"negative events":                     {"ten_a", at, "OK", -1, "OK", 1, 0, &seq, at},
		"negative anchors":                    {"ten_a", at, "OK", 1, "OK", -1, 0, &seq, at},
		"negative findings":                   {"ten_a", at, "OK", 1, "FINDINGS", 1, -1, nil, nil},
		"a newest sequence below 1":           {"ten_a", at, "OK", 1, "OK", 1, 0, &neg, at},
		"a newest sequence with no time":      {"ten_a", at, "OK", 1, "OK", 1, 0, &seq, nil},
		"a newest time with no sequence":      {"ten_a", at, "OK", 1, "OK", 1, 0, nil, at},
		"OK with no anchor read":              {"ten_a", at, "OK", 1, "OK", 0, 0, nil, nil},
		"NO_ANCHORS with an anchor read":      {"ten_a", at, "OK", 1, "NO_ANCHORS", 2, 0, nil, nil},
		"FINDINGS with no finding":            {"ten_a", at, "OK", 1, "FINDINGS", 1, 0, nil, nil},
		"OK with a finding":                   {"ten_a", at, "OK", 1, "OK", 1, 1, &seq, at},
		"a newest anchor on a failed outcome": {"ten_a", at, "OK", 1, "ERROR", 1, 0, &seq, at},
	}
	for name, args := range cases {
		if _, err := admin.Exec(ctx(t), insertResult, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	good := [][]any{
		{"ten_a", at, "OK", 1, "OK", 2, 0, &seq, at},
		{"ten_a", at, "OK", 0, "OK", 2, 0, nil, nil}, // matching anchors, every one stamped from the future: no newest
		{"ten_a", at, "BREAK", 0, "NOT_CHECKED", 0, 0, nil, nil},
		{"ten_a", at, "ERROR", 0, "NOT_CHECKED", 0, 0, nil, nil},
		{"ten_a", at, "OK", 4, "NO_ANCHORS", 0, 0, nil, nil},
		{"ten_a", at, "OK", 4, "FINDINGS", 3, 2, nil, nil},
		{"ten_a", at, "OK", 4, "ERROR", 0, 0, nil, nil},
	}
	for i, args := range good {
		if _, err := admin.Exec(ctx(t), insertResult, args...); err != nil {
			t.Errorf("a result the verifier writes was refused (case %d): %v", i, err)
		}
	}
}
