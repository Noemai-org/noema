package db_test

// A2389 (the independent read of migration 0199, noema#1793; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-21): the identity `id` of record_verification_result is
// GENERATED ALWAYS, yet any role that can INSERT may set it with OVERRIDING SYSTEM VALUE. record/anchorstatus reads "the newest result" as ORDER BY id DESC LIMIT 1, so a result written
// with a high explicit id would hide every later run, and the sequence would later collide with it. The id is the database's: whatever an insert names, the stored id is the sequence's next
// value, in the order the rows were written. Every value is SYNTHETIC.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// The writer holds INSERT only, so its inserts cannot RETURN the id; the tests read the stored ids as the administrator.
const insertResultOverriding = `INSERT INTO record_verification_result (id, tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings)
	OVERRIDING SYSTEM VALUE VALUES ($1, 'ten_a', $2, 'OK', 3, 'NO_ANCHORS', 0, 0)`

const insertResultPlain = `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings)
	VALUES ('ten_a', $1, 'OK', 3, 'NO_ANCHORS', 0, 0)`

// The result writer names a very high id: the row gets the sequence's id, and the run written after it is still the newest by id.
func TestAnIdTheWriterNamesIsReplacedByTheSequencesNext(t *testing.T) {
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	wr := testpg.ResultWriterLogin(t, admin, dsn)
	const high = int64(9_000_000_000)
	first := stampOf()
	if _, err := wr.Exec(ctx(t), insertResultOverriding, high, first); err != nil {
		t.Fatalf("the writer's insert with an explicit id: %v", err)
	}
	if _, err := wr.Exec(ctx(t), insertResultPlain, first.Add(time.Hour)); err != nil {
		t.Fatalf("the writer's next insert: %v", err)
	}
	var forced, later int64
	if err := admin.QueryRow(ctx(t), `SELECT id FROM record_verification_result WHERE verified_at = $1`, first).Scan(&forced); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx(t), `SELECT id FROM record_verification_result WHERE verified_at = $1`, first.Add(time.Hour)).Scan(&later); err != nil {
		t.Fatal(err)
	}
	if forced == high {
		t.Errorf("the stored id is the one the writer named (%d): a result with a high id would be read as the newest for ever", high)
	}
	if later <= forced {
		t.Errorf("the run written second has id %d, not above the first's %d: the newest run would not be read as the newest", later, forced)
	}
	var newest time.Time
	if err := admin.QueryRow(ctx(t), `SELECT verified_at FROM record_verification_result WHERE tenant_id = 'ten_a' ORDER BY id DESC LIMIT 1`).Scan(&newest); err != nil || !newest.Equal(first.Add(time.Hour)) {
		t.Errorf("the newest result by id is verified at %v (%v), want the second run's %v", newest, err, first.Add(time.Hour))
	}
}

// The same holds for a superuser who switches the triggers off for the session: the rule is the table's, not the caller's.
func TestAnIdNamedUnderReplicaRoleIsReplacedToo(t *testing.T) {
	admin, _ := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	conn, err := admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx(t), insertResultOverriding, int64(9_000_000_001), stampOf()); err != nil {
		t.Fatalf("the insert under replica role: %v", err)
	}
	var got int64
	if err := admin.QueryRow(ctx(t), `SELECT id FROM record_verification_result`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == 9_000_000_001 {
		t.Errorf("a session that skips origin-only triggers set the id (%d): the trigger must be ENABLE ALWAYS", got)
	}
}
