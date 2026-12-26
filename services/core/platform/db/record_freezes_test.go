package db_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// freezeEvents appends, as the owner, two targets' freeze rows, a clearing by `admin` that names a row, and an event that is no freeze row, for the tenant.
func freezeEvents(t *testing.T, pool *pgxpool.Pool, tenant string) {
	t.Helper()
	if _, err := pool.Exec(ctx(t), `ALTER TABLE record_event DISABLE TRIGGER USER`); err != nil { // the rows are unsigned SYNTHETIC ones: only the read is under test
		t.Fatal(err)
	}
	for i, e := range [][3]string{{"core-trust", "CONTRADICTION_FREEZE_SET", "frz_one"}, {"core-trust", "CONTRADICTION_FREEZE_SET", "frz_two"}, {"core-trust", "DECISION_MADE", "frz_one"},
		{"admin", "CONTRADICTION_FREEZE_CLEARED", "recev_other"}, {"core-trust", "CONTRADICTION_FREEZE_CLEARED", "frz_two"}} {
		if _, err := pool.Exec(ctx(t), `INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, sig_key_id, sig_value, signed_jcs)
			VALUES ('recev_' || $1::text || $2::int, $1, $2, 'p', 'h' || $1::text || $2::int, $3, $4, $5, 'ph', 'c', now(), '3.0', $3, '{}', 'k', 's', 'j')`, tenant, i+1, e[0], e[1], e[2]); err != nil {
			t.Fatal(err)
		}
	}
}

// DEBT-60 (RES-02; REQ-RES-002, REQ-SEC-004; INV-11, INV-20): one target's freeze rows, and every clearing `admin` wrote (it names a row and not a target), in the order of the chain, of the login's own
// tenant and of nothing else.
func TestTheFreezesOfATargetAreReadByTargetForTheLoginsTenantOnly(t *testing.T) {
	pool, dsn := migratedDSN(t)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	freezeEvents(t, pool, "ten_a")
	freezeEvents(t, pool, "ten_b")
	login := testpg.TenantLogin(t, pool, dsn, "record_read", "ten_a")
	rows, err := login.Query(ctx(t), `SELECT event_id || ' ' || event_type FROM record_read_freezes_t('frz_one')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "recev_ten_a1 CONTRADICTION_FREEZE_SET" || got[1] != "recev_ten_a4 CONTRADICTION_FREEZE_CLEARED" {
		t.Fatalf("the freezes of the target: %v; want its SET and the admin's clearing, of ten_a", got)
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw"} {
		wantCode(t, try(t, pool, role, `SELECT * FROM record_read_freezes_t('frz_one')`), denied, role+" calling record_read_freezes_t")
	}
}
