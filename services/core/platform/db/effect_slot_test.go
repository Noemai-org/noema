package db_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// EXE-14 (REQ-EXE-009; INV-31, INV-37, AGENT-08; A851: UNIQUE (tenant_id, slot_key, slot_epoch)). SYNTHETIC data only.
//
// The effect slot is the place where one logical write per original (a failed debit, a charge) is decided before any dispatch. capability_id and logical_key are attributes of the slot and never part of its
// key, so a reverse and a refund of one original meet in the same slot. A retry of the same logical write keeps its slot under a new grant; any other holder is refused. A slot is released, and its epoch
// advances, only on authoritative absence and a new Trust decision. The tests run as the tenant's own Execution login, through the functions that are the only write path.

type slotWorld struct {
	admin *pgxpool.Pool
	execA *pgxpool.Pool
	execB *pgxpool.Pool
}

func newSlotWorld(t *testing.T) *slotWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	for _, q := range []string{
		`INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`,
		`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		 SELECT d, tn, ('{"decision_id":"'||d||'","tenant_id":"'||tn||'","outcome":"ALLOW","sig":{"key_id":"k1","value":"aa"}}')::jsonb || ` + testpg.BoundFieldsSQL + `, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa'
		 FROM (VALUES ('dec_1','ten_a'), ('dec_2','ten_a'), ('dec_3','ten_a'), ('dec_b1','ten_b')) AS v(d, tn)`,
		`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		 VALUES ('dec_rej', 'ten_a', '{"decision_id":"dec_rej","tenant_id":"ten_a","outcome":"REJECT","sig":{"key_id":"k1","value":"aa"}}'::jsonb || ` + testpg.BoundFieldsSQL + `, 'REJECT', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')`,
	} {
		if _, err := admin.Exec(ctx(t), q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return &slotWorld{admin: admin, execA: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a"), execB: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b")}
}

type slotResult struct {
	Epoch int
	State string
	Taken bool
}

func (w *slotWorld) reserve(t testing.TB, pool *pgxpool.Pool, slot, capability, logical, grant, decision string) (slotResult, error) {
	t.Helper()
	var r slotResult
	err := pool.QueryRow(ctx(t), `SELECT slot_epoch, state, taken FROM effect_slot_reserve($1, $2, $3, $4, $5)`, slot, capability, logical, grant, decision).Scan(&r.Epoch, &r.State, &r.Taken)
	return r, err
}

func (w *slotWorld) advance(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, to string) error {
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_advance($1, $2, $3)`, slot, epoch, to)
	return err
}

func (w *slotWorld) release(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, decision string) error {
	// The instant of the absence is the connector's recorded find_effect answer (SR on noema#1181): the helper records one, then releases on it.
	if _, err := pool.Exec(ctx(t), `SELECT effect_slot_record_absence($1, $2, now(), 'read_' || clock_timestamp()::text)`, slot, epoch); err != nil {
		return err
	}
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_release($1, $2, $3)`, slot, epoch, decision)
	return err
}

func (w *slotWorld) rows(t testing.TB, slot string) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM effect_slot WHERE slot_key = $1`, slot).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const (
	revCap = "fin.cap.reverse_failed_debit"
	refCap = "fin.cap.refund_unmatched_charge"
)

// REQ-EXE-009, A851: the key is exactly (tenant_id, slot_key, slot_epoch); a second row with the same key is refused by the database, whatever the writer does.
func TestEffectSlotKeyIsExactlyTenantSlotKeyAndEpoch(t *testing.T) {
	w := newSlotWorld(t)
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT pg_get_constraintdef(c.oid) FROM pg_constraint c WHERE c.conrelid = 'effect_slot'::regclass AND c.contype = 'u'`).Scan(&def); err != nil {
		t.Fatalf("the unique constraint: %v", err)
	}
	if def != "UNIQUE (tenant_id, slot_key, slot_epoch)" {
		t.Fatalf("A851: the key is exactly (tenant_id, slot_key, slot_epoch), got %q", def)
	}
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	_, err := w.admin.Exec(ctx(t), `INSERT INTO effect_slot (tenant_id, slot_key, slot_epoch, capability_id, logical_key, state, last_grant_id, holder_decision_id) VALUES ('ten_a', 'slot_1', 1, $1, 'lk_other', 'RESERVED', 'grt_9', 'dec_9')`, refCap)
	wantCode(t, err, "23505", "a second row with the same key")
}

// REQ-EXE-009, INV-31: the first holder reserves; a retry of the same logical write keeps its slot under a new grant; any other holder, including another capability on the same original, is refused.
func TestEffectSlotHolderRules(t *testing.T) {
	w := newSlotWorld(t)
	r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1")
	if err != nil || r != (slotResult{1, "RESERVED", false}) {
		t.Fatalf("first reservation: %+v %v", r, err)
	}
	r, err = w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_2", "dec_2")
	if err != nil || r != (slotResult{1, "RESERVED", false}) {
		t.Fatalf("a retry of the same logical write keeps its slot under a new grant: %+v %v", r, err)
	}
	var last string
	if err := w.admin.QueryRow(ctx(t), `SELECT last_grant_id FROM effect_slot WHERE slot_key = 'slot_1'`).Scan(&last); err != nil || last != "grt_2" {
		t.Fatalf("the slot records the new grant: %q %v", last, err)
	}
	r, err = w.reserve(t, w.execA, "slot_1", refCap, "lk_1", "grt_3", "dec_2")
	if err != nil || !r.Taken || r.Epoch != 1 {
		t.Fatalf("another capability on the same original is refused (REMEDY_SLOT_TAKEN): %+v %v", r, err)
	}
	r, err = w.reserve(t, w.execA, "slot_1", revCap, "lk_other", "grt_4", "dec_2")
	if err != nil || !r.Taken {
		t.Fatalf("another logical write of the same capability is refused: %+v %v", r, err)
	}
	if n := w.rows(t, "slot_1"); n != 1 {
		t.Fatalf("AC2: no path reserves two slots for one original: %d rows", n)
	}
}

// REQ-EXE-009: the slot states and the arrows between them. An unknown outcome keeps the slot held.
func TestEffectSlotStateGraph(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.advance(w.execA, t, "slot_1", 1, "APPLIED"), "23", "RESERVED to APPLIED skips DISPATCHED")
	for _, to := range []string{"DISPATCHED", "UNKNOWN", "APPLIED"} {
		if err := w.advance(w.execA, t, "slot_1", 1, to); err != nil {
			t.Fatalf("advance to %s: %v", to, err)
		}
	}
	for _, to := range []string{"RESERVED", "DISPATCHED", "UNKNOWN", "RELEASED"} {
		wantCode(t, w.advance(w.execA, t, "slot_1", 1, to), "23", "APPLIED is final: to "+to)
	}
	if _, err := w.reserve(t, w.execA, "slot_2", revCap, "lk_2", "grt_5", "dec_1"); err != nil {
		t.Fatal(err)
	}
	if err := w.advance(w.execA, t, "slot_2", 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	if err := w.advance(w.execA, t, "slot_2", 1, "UNKNOWN"); err != nil {
		t.Fatal(err)
	}
	r, err := w.reserve(t, w.execA, "slot_2", refCap, "lk_3", "grt_6", "dec_2")
	if err != nil || !r.Taken || r.State != "UNKNOWN" {
		t.Fatalf("INV-37: an unknown outcome keeps the slot held: %+v %v", r, err)
	}
}

// REQ-EXE-009, INV-37, AGENT-08: a release needs a recorded ALLOW decision of the tenant that is not the holder's own decision; the epoch then advances and any holder may reserve the next epoch.
func TestEffectSlotReleaseNeedsANewTrustDecision(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if err := w.advance(w.execA, t, "slot_1", 1, to); err != nil {
			t.Fatal(err)
		}
	}
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_1"), "23", "the holder's own decision is not a new decision")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_rej"), "23", "a decision that is not ALLOW")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_b1"), "23", "another tenant's decision")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_nope"), "23", "an unknown decision")
	if n := w.rows(t, "slot_1"); n != 1 {
		t.Fatalf("a refused release writes nothing: %d rows", n)
	}
	if err := w.release(w.execA, t, "slot_1", 1, "dec_2"); err != nil {
		t.Fatalf("release on a new ALLOW decision: %v", err)
	}
	r, err := w.reserve(t, w.execA, "slot_1", refCap, "lk_9", "grt_7", "dec_2")
	if err != nil || r != (slotResult{2, "RESERVED", false}) {
		t.Fatalf("after a release the epoch advances and any holder may reserve it: %+v %v", r, err)
	}
	if n := w.rows(t, "slot_1"); n != 2 {
		t.Fatalf("the released epoch stays as history: %d rows", n)
	}
}

// REQ-EXE-009: a slot that was reserved and never dispatched may be released too, and an APPLIED slot may not.
func TestEffectSlotAppliedIsNeverReleased(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "APPLIED"} {
		if err := w.advance(w.execA, t, "slot_1", 1, to); err != nil {
			t.Fatal(err)
		}
	}
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_2"), "23", "an applied slot is never released")
}

// INV-12, REQ-SEC-004: the tenant comes from the login, never from an argument; tenants do not see or block each other.
func TestEffectSlotIsTenantScoped(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	r, err := w.reserve(t, w.execB, "slot_1", refCap, "lk_b", "grt_b1", "dec_b1")
	if err != nil || r != (slotResult{1, "RESERVED", false}) {
		t.Fatalf("another tenant's same slot key is a different slot: %+v %v", r, err)
	}
	var n int
	if err := w.execB.QueryRow(ctx(t), `SELECT count(*) FROM effect_slot`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("a login reads only its own tenant's slots: %d %v", n, err)
	}
}

// REQ-EXE-009 (Security): no direct write path. Execution holds SELECT only; the functions are the writers; a row is never deleted or truncated and its key and attributes never change.
func TestEffectSlotHasNoDirectWritePath(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO effect_slot (tenant_id, slot_key, slot_epoch, capability_id, logical_key, state, last_grant_id, holder_decision_id) VALUES ('ten_a', 'slot_9', 1, 'c', 'l', 'RESERVED', 'g', 'd')`,
		`UPDATE effect_slot SET state = 'APPLIED'`,
		`DELETE FROM effect_slot`,
	} {
		wantCode(t, w.execA.QueryRow(ctx(t), stmt).Scan(), "42", "execution_rw direct write: "+stmt)
	}
	for _, role := range []string{"trust_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_read"} {
		wantCode(t, try(t, w.admin, role, `SELECT 1 FROM effect_slot`), "42", role+" reads the slot table")
	}
	for _, stmt := range []string{
		`UPDATE effect_slot SET capability_id = 'fin.cap.other'`,
		`UPDATE effect_slot SET logical_key = 'other'`,
		`UPDATE effect_slot SET slot_key = 'other'`,
		`DELETE FROM effect_slot`,
		`TRUNCATE effect_slot`,
	} {
		_, err := w.admin.Exec(ctx(t), stmt)
		wantCode(t, err, "23", "even the owner cannot: "+stmt)
	}
}

// REQ-EXE-009 acceptance 1 (property test, red first): concurrent requests on one original, in any interleaving, end with exactly one slot row and one holder. 24 slot keys, 8 distinct logical writers
// each (two capabilities), all released at once; and the same logical write retried concurrently under distinct grants keeps one row.
func TestEffectSlotConcurrentHoldersGiveOneSlotPerOriginal(t *testing.T) {
	w := newSlotWorld(t)
	const keys, writers = 24, 8
	var wg sync.WaitGroup
	winners := make([]int, keys)
	var mu sync.Mutex
	start := make(chan struct{})
	for k := 0; k < keys; k++ {
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(k, i int) {
				defer wg.Done()
				<-start
				capID := revCap
				if i%2 == 1 {
					capID = refCap
				}
				r, err := w.reserve(t, w.execA, fmt.Sprintf("orig_%02d", k), capID, fmt.Sprintf("lk_%d", i), fmt.Sprintf("grt_%d_%d", k, i), "dec_1")
				if err != nil {
					t.Errorf("reserve: %v", err)
					return
				}
				if !r.Taken {
					mu.Lock()
					winners[k]++
					mu.Unlock()
				}
			}(k, i)
		}
	}
	close(start)
	wg.Wait()
	for k := 0; k < keys; k++ {
		if winners[k] != 1 {
			t.Fatalf("original %d: %d holders won, want exactly one", k, winners[k])
		}
		if n := w.rows(t, fmt.Sprintf("orig_%02d", k)); n != 1 {
			t.Fatalf("original %d: %d slot rows, want exactly one", k, n)
		}
	}
	wg = sync.WaitGroup{}
	start = make(chan struct{})
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			r, err := w.reserve(t, w.execA, "retry_1", revCap, "lk_same", fmt.Sprintf("grt_r%d", i), "dec_1")
			if err != nil || r.Taken || r.Epoch != 1 {
				t.Errorf("a concurrent retry of the same logical write: %+v %v", r, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if n := w.rows(t, "retry_1"); n != 1 {
		t.Fatalf("one logical write, one row: %d", n)
	}
}

// REQ-EXE-009, REQ-CAP-007, INV-37 (CON-11): the slot key is the key the connector contract carries in `apply`, so the table accepts exactly the characters that contract allows
// (`^[A-Za-z0-9_.:|-]{1,200}$`). A key the connector would refuse must never hold a slot, or the slot could be reserved and never dispatched. The check is target-neutral: no connector, no vertical term.
func TestEffectSlotKeyUsesTheConnectorContractCharacterSet(t *testing.T) {
	w := newSlotWorld(t)
	for _, ok := range []string{"slot_1", "a.b:c|d-e_F9", "S"} {
		if _, err := w.reserve(t, w.execA, ok, revCap, "lk_"+ok, "grt_1", "dec_1"); err != nil {
			t.Fatalf("a slot key the connector contract allows (%q) is refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"has space", "slash/key", "quote'key", "new\nline", "tilde~key", "é"} {
		_, err := w.reserve(t, w.execA, bad, revCap, "lk_bad", "grt_2", "dec_1")
		wantCode(t, err, "23514", "a slot key outside the connector contract's character set: "+bad)
	}
}

// slotInUnknown is a slot whose write has an unknown outcome: the state in which a release is considered.
func slotInUnknown(t *testing.T, w *slotWorld, slot string) {
	t.Helper()
	if _, err := w.reserve(t, w.execA, slot, revCap, "lk_"+slot, "grt_"+slot, "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if err := w.advance(w.execA, t, slot, 1, to); err != nil {
			t.Fatal(err)
		}
	}
}

// SR finding on noema#1181 (REQ-EXE-009, INV-37): a repeat release never overwrites the evidence of the first. The first release's decision and instant stay, and the second is refused.
func TestEffectSlotRepeatReleaseNeverOverwritesEvidence(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	if err := w.release(w.execA, t, "slot_1", 1, "dec_2"); err != nil {
		t.Fatalf("the first release: %v", err)
	}
	var by string
	var at time.Time
	read := func() {
		if err := w.admin.QueryRow(ctx(t), `SELECT released_by_decision_id, absent_as_of FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&by, &at); err != nil {
			t.Fatal(err)
		}
	}
	read()
	first, firstAt := by, at
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "dec_3"), "23", "a repeat release")
	if _, err := w.admin.Exec(ctx(t), `UPDATE effect_slot SET absent_as_of = absent_as_of + interval '1 hour' WHERE slot_key = 'slot_1' AND slot_epoch = 1`); err == nil {
		t.Fatal("the evidence of a released slot is changed by a direct update")
	}
	read()
	if by != first || !at.Equal(firstAt) {
		t.Fatalf("a repeat release overwrote the evidence: %q %v, was %q %v", by, at, first, firstAt)
	}
}

// SR finding on noema#1181 (INV-37, REQ-CAP-007): the instant of the absence is the connector's find_effect answer (ABSENT_AUTHORITATIVE), recorded first; a release takes it from that record and has no
// timestamp argument for the caller to choose. With no recorded absence there is nothing to release on.
func TestEffectSlotReleaseTakesTheAbsenceFromTheRecordedFindEffectAnswer(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	_, err := w.execA.Exec(ctx(t), `SELECT effect_slot_release('slot_1', 1, 'dec_2')`)
	wantCode(t, err, "23", "a release with no recorded find_effect answer")
	if _, err := w.execA.Exec(ctx(t), `SELECT effect_slot_record_absence('slot_1', 1, now(), 'read_1')`); err != nil {
		t.Fatalf("record the find_effect answer: %v", err)
	}
	if _, err := w.execA.Exec(ctx(t), `SELECT effect_slot_release('slot_1', 1, 'dec_2')`); err != nil {
		t.Fatalf("release on the recorded answer: %v", err)
	}
	var viaAnswer bool
	if err := w.admin.QueryRow(ctx(t), `SELECT s.absent_as_of = a.as_of FROM effect_slot s JOIN effect_slot_absence a ON (a.tenant_id, a.slot_key, a.slot_epoch) = (s.tenant_id, s.slot_key, s.slot_epoch) WHERE s.slot_key = 'slot_1'`).Scan(&viaAnswer); err != nil || !viaAnswer {
		t.Fatalf("the released slot's instant is the recorded answer's: %v %v", viaAnswer, err)
	}
}

// SR finding on noema#1181 (INV-37): an absence answer from the future, or from before the slot's last dispatch, proves nothing and is refused.
func TestEffectSlotAbsenceAnswerMustFollowTheLastDispatchAndNotBeInTheFuture(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	_, err := w.execA.Exec(ctx(t), `SELECT effect_slot_record_absence('slot_1', 1, now() + interval '1 hour', 'read_f')`)
	wantCode(t, err, "23", "an answer from the future")
	_, err = w.execA.Exec(ctx(t), `SELECT effect_slot_record_absence('slot_1', 1, now() - interval '1 day', 'read_p')`)
	wantCode(t, err, "23", "an answer from before the last dispatch")
	_, err = w.execA.Exec(ctx(t), `SELECT effect_slot_record_absence('slot_1', 1, now(), '')`)
	wantCode(t, err, "23", "an answer with no read reference")
	if n := w.countAbsence(t); n != 0 {
		t.Fatalf("a refused answer writes nothing: %d rows", n)
	}
}

func (w *slotWorld) countAbsence(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM effect_slot_absence`).Scan(&n); err != nil {
		t.Fatalf("effect_slot_absence: %v", err)
	}
	return n
}
