package db_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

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
	outA  *pgxpool.Pool // the tenant's Outcome login: the only writer of a finding (A888)
}

func newSlotWorld(t *testing.T) *slotWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	return newSlotWorldOn(t, admin, dsn)
}

// newSlotWorldOn seeds the slot world on a database that is already migrated, by whichever login migrated it (noema#1364, A1006: the non-superuser migration login).
func newSlotWorldOn(t *testing.T, admin *pgxpool.Pool, dsn string) *slotWorld {
	t.Helper()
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
	return &slotWorld{admin: admin, execA: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a"), execB: testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b"), outA: testpg.TenantLogin(t, admin, dsn, "outcome_rw", "ten_a")}
}

type slotResult struct {
	Epoch  int
	State  string
	Taken  bool
	Result string // A888: RESERVED, VERIFY_BY_KEY, ALREADY_CORRECTED or REMEDY_SLOT_TAKEN
}

// reserve is what the spend transaction does (A888, Codex P2 on noema#1181): the grant exists for the decision, is spent in this very transaction, and the slot is reserved in it. The grant is
// created here when the test has not made it; the call is refused when the transaction cannot spend it.
func (w *slotWorld) reserve(t testing.TB, pool *pgxpool.Pool, slot, capability, logical, grant, decision string) (slotResult, error) {
	t.Helper()
	w.newGrant(t, w.tenantOf(pool), decision, grant, slot)
	return w.spendAndReserve(t, pool, true, slot, capability, logical, grant, decision)
}

func (w *slotWorld) tenantOf(pool *pgxpool.Pool) string {
	if pool == w.execB {
		return "ten_b"
	}
	return "ten_a"
}

// newGrant makes a grant for an existing decision when there is none yet (the grant is Trust's; the tests use the admin login to stand in for it). A reservation needs a grant whose `slot_key`
// (decision-grant.v2, A890) is the slot's (A944); an empty `slot` leaves the member out of the stored document.
func (w *slotWorld) newGrant(t testing.TB, tenant, decision, grant, slot string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		 SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text, 'capability_id', 'sim.cap.reverse_failed_debit', 'target_ref', 'tgt_' || $1, 'correlation_id', 'cor_' || $1) || jsonb_strip_nulls(jsonb_build_object('slot_key', NULLIF($4::text, ''))) || `+testpg.GrantBoundSQL+`, 'pol_1', '1', now() + interval '1 hour', 'k1', 'aa'
		 FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3
		 ON CONFLICT DO NOTHING`, grant, tenant, decision, slot); err != nil {
		t.Fatalf("new grant %s: %v", grant, err)
	}
}

// spendAndReserve runs the reservation in one transaction, with the spend of the grant before it when `spend` is true.
func (w *slotWorld) spendAndReserve(t testing.TB, pool *pgxpool.Pool, spend bool, slot, capability, logical, grant, decision string) (slotResult, error) {
	t.Helper()
	var r slotResult
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		return r, err
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if spend {
		if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grant); err != nil {
			return r, err
		}
	}
	if err := tx.QueryRow(ctx(t), `SELECT slot_epoch, state, taken, result FROM effect_slot_reserve($1, $2, $3, $4, $5)`, slot, capability, logical, grant, decision).Scan(&r.Epoch, &r.State, &r.Taken, &r.Result); err != nil {
		return r, err
	}
	return r, tx.Commit(ctx(t))
}

// advance is advanceBy as the slot's holding grant (A944: only the grant that holds the slot advances it); the grant is read through the admin login as the holder knows its own.
func (w *slotWorld) advance(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, to string) error {
	var grant string
	if err := w.admin.QueryRow(ctx(t), `SELECT last_grant_id FROM effect_slot WHERE slot_key = $1 AND slot_epoch = $2`, slot, epoch).Scan(&grant); err != nil {
		return err
	}
	return w.advanceBy(pool, t, slot, epoch, to, grant)
}

// advanceBy is the advance a holder makes (A944): the holding grant is named, and only it moves the slot.
func (w *slotWorld) advanceBy(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, to, grant string) error {
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_advance($1, $2, $3, $4)`, slot, epoch, to, grant)
	return err
}

// finding records the Outcome finding (a find_effect answer of ABSENT_AUTHORITATIVE, with its as_of) as the tenant's Outcome login. Execution has no way to write one (A888).
func (w *slotWorld) finding(pool *pgxpool.Pool, t testing.TB, id, slot string, epoch int) error {
	_, err := pool.Exec(ctx(t), `SELECT effect_slot_record_finding($1, $2, $3, now(), 'read_' || $1)`, id, slot, epoch)
	return err
}

// newDecision records a new ALLOW decision and a grant for it, after whatever happened before (created_at is the database's own clock). It cites no finding and names no slot.
func (w *slotWorld) newDecision(t testing.TB, decision, grant string) {
	t.Helper()
	w.newDecisionRef(t, decision, grant, "", 0, "")
}

// newDecisionRef is newDecision for a decision that cites an Outcome finding (A921: the decision's optional `evidence_finding_ref`, decision-record.v3) and a grant that names the slot
// (A890, A921: decision-grant.v2's `slot_key`, and A944: its `slot_epoch`). An empty or zero argument leaves the member out of the stored document.
func (w *slotWorld) newDecisionRef(t testing.TB, decision, grant, slot string, epoch int, finding string) {
	t.Helper()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		  VALUES ($1::text, 'ten_a', jsonb_build_object('decision_id', $1::text, 'tenant_id', 'ten_a', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || jsonb_strip_nulls(jsonb_build_object('evidence_finding_ref', NULLIF($2::text, ''))) || ` + testpg.BoundFieldsSQL + `, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')`, []any{decision, finding}},
		{`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		  VALUES ($1::text, 'ten_a', $2::text, 'n_' || $1::text, jsonb_build_object('decision_id', $2::text, 'tenant_id', 'ten_a', 'capability_id', 'sim.cap.reverse_failed_debit', 'target_ref', 'tgt_' || $1::text, 'correlation_id', 'cor_' || $1::text) || jsonb_strip_nulls(jsonb_build_object('slot_key', NULLIF($3::text, ''), 'slot_epoch', NULLIF($4::int, 0))) || ` + testpg.GrantBoundSQL + `, 'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`, []any{grant, decision, slot, epoch}},
	} {
		if _, err := w.admin.Exec(ctx(t), q.sql, q.args...); err != nil {
			t.Fatalf("new decision %s: %v", decision, err)
		}
	}
}

// release is what the spend transaction of a NEW grant does (A888): spend the grant (one grant_spend row, then the status change, as E8 does) and release the slot in the same transaction,
// citing the finding. Execution never frees a slot on its own decision.
func (w *slotWorld) release(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, grant, decision, finding string) error {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grant); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx(t), `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = $1`, grant); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx(t), `SELECT effect_slot_release($1, $2, $3, $4, $5)`, slot, epoch, grant, decision, finding); err != nil {
		return err
	}
	return tx.Commit(ctx(t))
}

// releaseInSavepoint is release with the spend of the grant made inside a savepoint (A921): the grant_spend row then belongs to a subtransaction, and the same-transaction check refuses it.
func (w *slotWorld) releaseInSavepoint(pool *pgxpool.Pool, t testing.TB, slot string, epoch int, grant, decision, finding string) error {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `SAVEPOINT spend`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grant); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx(t), `SELECT effect_slot_release($1, $2, $3, $4, $5)`, slot, epoch, grant, decision, finding); err != nil {
		return err
	}
	return tx.Commit(ctx(t))
}

// released is the whole legitimate path: a finding by Outcome, then a new decision and grant, then the release inside the spend transaction.
func (w *slotWorld) released(t testing.TB, slot string, epoch int, finding, decision, grant string) {
	t.Helper()
	if err := w.finding(w.outA, t, finding, slot, epoch); err != nil {
		t.Fatalf("finding %s: %v", finding, err)
	}
	w.newDecisionRef(t, decision, grant, slot, epoch, finding)
	if err := w.release(w.execA, t, slot, epoch, grant, decision, finding); err != nil {
		t.Fatalf("release on %s: %v", finding, err)
	}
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
	revCap = "sim.cap.reverse_failed_debit"
	refCap = "sim.cap.refund_unmatched_charge"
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
	if err != nil || r != (slotResult{1, "RESERVED", false, "RESERVED"}) {
		t.Fatalf("first reservation: %+v %v", r, err)
	}
	r, err = w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_2", "dec_2")
	if err != nil || r != (slotResult{1, "RESERVED", false, "RESERVED"}) {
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
	for _, to := range []string{"DISPATCHED", "APPLIED"} {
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
	if err != nil || !r.Taken || r.State != "UNKNOWN" || r.Result != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("INV-37: an unknown outcome keeps the slot held: %+v %v", r, err)
	}
	wantCode(t, w.advance(w.execA, t, "slot_2", 1, "RELEASED"), "23", "advance never releases: only the release function does, with its evidence")
	if _, err := w.reserve(t, w.execA, "slot_3", revCap, "lk_4", "grt_7", "dec_1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.advance(w.execA, t, "slot_3", 1, "RELEASED"), "23", "A888: a slot that was never dispatched has nothing to release on")
}

// A888: what a reserve answers when the slot is already held. The same key (capability and logical key) on a slot that was dispatched or whose outcome is unknown is told to verify by key and not to send;
// on an applied slot, ALREADY_CORRECTED; any other key, REMEDY_SLOT_TAKEN. A retry on a slot that was only reserved keeps it.
func TestEffectSlotReserveResultsFollowA888(t *testing.T) {
	w := newSlotWorld(t)
	for _, c := range []struct {
		slot string
		path []string
		same string
	}{
		{"slot_r", nil, "RESERVED"},
		{"slot_d", []string{"DISPATCHED"}, "VERIFY_BY_KEY"},
		{"slot_u", []string{"DISPATCHED", "UNKNOWN"}, "VERIFY_BY_KEY"},
		{"slot_a", []string{"DISPATCHED", "APPLIED"}, "ALREADY_CORRECTED"},
	} {
		if _, err := w.reserve(t, w.execA, c.slot, revCap, "lk_"+c.slot, "grt_"+c.slot, "dec_1"); err != nil {
			t.Fatal(err)
		}
		for _, to := range c.path {
			if err := w.advance(w.execA, t, c.slot, 1, to); err != nil {
				t.Fatal(err)
			}
		}
		r, err := w.reserve(t, w.execA, c.slot, revCap, "lk_"+c.slot, "grt_2_"+c.slot, "dec_2")
		if err != nil || r.Result != c.same || r.Epoch != 1 || r.Taken {
			t.Fatalf("%s: the same key must answer %s, got %+v %v", c.slot, c.same, r, err)
		}
		for i, other := range []struct{ cap, lk string }{{refCap, "lk_" + c.slot}, {revCap, "lk_other"}} {
			r, err = w.reserve(t, w.execA, c.slot, other.cap, other.lk, fmt.Sprintf("grt_3_%d_%s", i, c.slot), "dec_2")
			if err != nil || r.Result != "REMEDY_SLOT_TAKEN" || !r.Taken || r.Epoch != 1 {
				t.Fatalf("%s: any other key must answer REMEDY_SLOT_TAKEN, got %+v %v", c.slot, r, err)
			}
		}
	}
}

// Codex P2 on noema#1181 (A888, INV-03, INV-37): a slot is reserved only in the spend transaction of a grant of an ALLOW decision of this tenant. A call with made-up grant and decision ids writes nothing,
// so it cannot take a slot from the legitimate holder.
func TestEffectSlotReserveNeedsAGrantSpentInThisTransaction(t *testing.T) {
	w := newSlotWorld(t)
	w.newGrant(t, "ten_a", "dec_1", "grt_ok", "slot_1")
	w.newGrant(t, "ten_a", "dec_2", "grt_other", "slot_1")
	w.newGrant(t, "ten_b", "dec_b1", "grt_b", "slot_1")
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = 'grt_ok'`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name            string
		spend           bool
		grant, decision string
	}{
		{"made-up grant and decision ids", false, "grt_nope", "dec_nope"},
		{"a real decision, a made-up grant", true, "grt_nope", "dec_1"},
		{"a grant nobody spent", false, "grt_other", "dec_2"},
		{"a grant spent in an earlier transaction", false, "grt_ok", "dec_1"},
		{"a grant of another decision", true, "grt_other", "dec_1"},
		{"another tenant's grant and decision", true, "grt_b", "dec_b1"},
	} {
		_, err := w.spendAndReserve(t, w.execA, c.spend, "slot_1", revCap, "lk_forged", c.grant, c.decision)
		wantCode(t, err, "23", c.name)
	}
	if n := w.rows(t, "slot_1"); n != 0 {
		t.Fatalf("a refused reservation writes nothing: %d rows", n)
	}
	r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_legit", "dec_1")
	if err != nil || r != (slotResult{1, "RESERVED", false, "RESERVED"}) {
		t.Fatalf("the legitimate holder is not blocked by the refused calls: %+v %v", r, err)
	}
}

// A888, REQ-EXE-009, INV-37, AGENT-08: the slot is released in one place only, the spend transaction of a NEW grant, on a decision newer than an Outcome finding that cites the slot. Nothing else frees it.
func TestEffectSlotReleaseNeedsANewGrantSpentInTheSameTransactionAfterAFinding(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.newDecision(t, "dec_old", "grt_old") // before the finding
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatalf("Outcome records the finding: %v", err)
	}
	w.newDecisionRef(t, "dec_new", "grt_new", "slot_1", 1, "fnd_1")
	w.newDecision(t, "dec_new2", "grt_new2")

	// called outside a spend transaction: refused (the grant is not spent in this transaction)
	_, err := w.execA.Exec(ctx(t), `SELECT effect_slot_release('slot_1', 1, 'grt_new', 'dec_new', 'fnd_1')`)
	wantCode(t, err, "23", "a release outside the grant's spend transaction")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_old", "dec_old", "fnd_1"), "23", "a decision no newer than the finding")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_1", "fnd_1"), "23", "the holder's own decision, and a grant that is not its decision's")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_rej", "fnd_1"), "23", "a decision that is not ALLOW")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_b1", "fnd_1"), "23", "another tenant's decision")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_nope", "fnd_1"), "23", "an unknown decision")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_new", "fnd_nope"), "23", "an unknown finding")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_new2", "dec_new", "fnd_1"), "23", "a grant that belongs to another decision")
	if n := w.rows(t, "slot_1"); n != 1 || w.state(t, "slot_1", 1) != "UNKNOWN" {
		t.Fatalf("a refused release writes nothing: %d rows, %s", n, w.state(t, "slot_1", 1))
	}
	if err := w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_new", "fnd_1"); err != nil {
		t.Fatalf("release in the spend transaction of a new grant on a decision newer than the finding: %v", err)
	}
	r, err := w.reserve(t, w.execA, "slot_1", refCap, "lk_9", "grt_7", "dec_new")
	if err != nil || r != (slotResult{2, "RESERVED", false, "RESERVED"}) {
		t.Fatalf("after a release the epoch advances and any holder may reserve it: %+v %v", r, err)
	}
	if n := w.rows(t, "slot_1"); n != 2 {
		t.Fatalf("the released epoch stays as history: %d rows", n)
	}
}

// Codex P2 on noema#1181 (A888): a DISPATCHED slot whose write was never answered may be released on a finding, as an UNKNOWN one may; a RESERVED one (never dispatched) has nothing to release on.
func TestEffectSlotDispatchedIsReleasableOnAFindingAndReservedIsNot(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_d", revCap, "lk_d", "grt_d", "dec_1"); err != nil {
		t.Fatal(err)
	}
	if err := w.advance(w.execA, t, "slot_d", 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	w.released(t, "slot_d", 1, "fnd_d", "dec_d2", "grt_d2")
	if st := w.state(t, "slot_d", 1); st != "RELEASED" {
		t.Fatalf("a dispatched slot with a finding is released: %s", st)
	}
	if _, err := w.reserve(t, w.execA, "slot_r", revCap, "lk_r", "grt_r", "dec_1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.finding(w.outA, t, "fnd_r", "slot_r", 1), "23", "a finding on a slot that was never dispatched has nothing to rest on")
	w.newDecision(t, "dec_r2", "grt_r2")
	wantCode(t, w.release(w.execA, t, "slot_r", 1, "grt_r2", "dec_r2", "fnd_d"), "23", "another slot's finding releases nothing")
	if st := w.state(t, "slot_r", 1); st != "RESERVED" {
		t.Fatalf("a reserved slot stays reserved: %s", st)
	}
}

// A888: a finding is Outcome's alone, and it is evidence, never a free instant. Execution cannot write one; a finding on a slot that is not held, from the future, or with no read reference is refused.
func TestEffectSlotFindingIsWrittenByOutcomeOnly(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	wantCode(t, w.finding(w.execA, t, "fnd_x", "slot_1", 1), "42", "execution writes a finding")
	_, err := w.outA.Exec(ctx(t), `SELECT effect_slot_record_finding('fnd_f', 'slot_1', 1, now() + interval '1 hour', 'read_f')`)
	wantCode(t, err, "23", "a finding from the future")
	_, err = w.outA.Exec(ctx(t), `SELECT effect_slot_record_finding('fnd_p', 'slot_1', 1, now() - interval '1 day', 'read_p')`)
	wantCode(t, err, "23", "a finding from before the last dispatch")
	_, err = w.outA.Exec(ctx(t), `SELECT effect_slot_record_finding('fnd_e', 'slot_1', 1, now(), '')`)
	wantCode(t, err, "23", "a finding with no read reference")
	wantCode(t, w.finding(w.outA, t, "fnd_n", "slot_nope", 1), "23", "a finding on a slot that does not exist")
	if n := w.countFindings(t); n != 0 {
		t.Fatalf("a refused finding writes nothing: %d rows", n)
	}
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`UPDATE effect_slot_finding SET read_ref = 'x'`, `DELETE FROM effect_slot_finding`} {
		_, err := w.admin.Exec(ctx(t), stmt)
		wantCode(t, err, "23", "findings are insert-only: "+stmt)
	}
}

// REQ-EXE-009: an APPLIED slot is never released, whatever the finding says.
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
	wantCode(t, w.finding(w.outA, t, "fnd_a", "slot_1", 1), "23", "an applied write has no absence to find")
	w.newDecision(t, "dec_a2", "grt_a2")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_a2", "dec_a2", "fnd_a"), "23", "an applied slot is never released")
	if st := w.state(t, "slot_1", 1); st != "APPLIED" {
		t.Fatalf("the slot stays applied: %s", st)
	}
}

// INV-12, REQ-SEC-004: the tenant comes from the login, never from an argument; tenants do not see or block each other.
func TestEffectSlotIsTenantScoped(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	r, err := w.reserve(t, w.execB, "slot_1", refCap, "lk_b", "grt_b1", "dec_b1")
	if err != nil || r != (slotResult{1, "RESERVED", false, "RESERVED"}) {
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
		`UPDATE effect_slot SET capability_id = 'sim.cap.other'`,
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
		if _, err := w.reserve(t, w.execA, ok, revCap, "lk_"+ok, "grt_"+ok, "dec_1"); err != nil {
			t.Fatalf("a slot key the connector contract allows (%q) is refused: %v", ok, err)
		}
	}
	for i, bad := range []string{"has space", "slash/key", "quote'key", "new\nline", "tilde~key", "é"} {
		_, err := w.reserve(t, w.execA, bad, revCap, "lk_bad", fmt.Sprintf("grt_bad_%d", i), "dec_1") // one grant per key: a grant names the key it was issued for (A944)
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

// SR and Codex findings on noema#1181 (REQ-EXE-009, INV-37): a repeat release never overwrites the evidence of the first. The first release's decision, grant and finding stay; the second is refused,
// and the stored evidence cannot be changed by a direct update either.
func TestEffectSlotRepeatReleaseNeverOverwritesEvidence(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.released(t, "slot_1", 1, "fnd_1", "dec_n1", "grt_n1")
	type ev struct{ dec, grant, finding string }
	read := func() ev {
		var e ev
		if err := w.admin.QueryRow(ctx(t), `SELECT released_by_decision_id, released_by_grant_id, release_finding_id FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&e.dec, &e.grant, &e.finding); err != nil {
			t.Fatal(err)
		}
		return e
	}
	first := read()
	if first != (ev{"dec_n1", "grt_n1", "fnd_1"}) {
		t.Fatalf("the evidence stored with the release: %+v", first)
	}
	wantCode(t, w.finding(w.outA, t, "fnd_2", "slot_1", 1), "23", "a released slot takes no further finding")
	w.newDecision(t, "dec_n2", "grt_n2")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_n2", "dec_n2", "fnd_1"), "23", "a repeat release")
	for _, stmt := range []string{
		`UPDATE effect_slot SET released_by_decision_id = 'dec_n2' WHERE slot_key = 'slot_1' AND slot_epoch = 1`,
		`UPDATE effect_slot SET release_finding_id = 'fnd_2' WHERE slot_key = 'slot_1' AND slot_epoch = 1`,
		`UPDATE effect_slot SET released_by_grant_id = 'grt_n2' WHERE slot_key = 'slot_1' AND slot_epoch = 1`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Fatalf("the evidence of a released slot is changed by a direct update: %s", stmt)
		}
	}
	if got := read(); got != first {
		t.Fatalf("a repeat release overwrote the evidence: %+v, was %+v", got, first)
	}
}

// Codex P1 on noema#1181 (A888, INV-37): a release carries its own evidence. A slot cannot be RELEASED without the decision, the grant and the finding that freed it, and a released slot
// whose evidence is missing is refused by the table itself, not only by the function.
func TestEffectSlotReleasedWithoutEvidenceIsRefusedByTheTable(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	_, err := w.admin.Exec(ctx(t), `UPDATE effect_slot SET state = 'RELEASED' WHERE slot_key = 'slot_1' AND slot_epoch = 1`)
	wantCode(t, err, "23", "released with no evidence")
	_, err = w.admin.Exec(ctx(t), `UPDATE effect_slot SET state = 'RELEASED', released_by_decision_id = 'dec_2', released_by_grant_id = 'grt_x' WHERE slot_key = 'slot_1' AND slot_epoch = 1`)
	wantCode(t, err, "23", "released with no finding")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("the slot stays held: %s", st)
	}
}

func (w *slotWorld) state(t testing.TB, slot string, epoch int) string {
	t.Helper()
	var st string
	if err := w.admin.QueryRow(ctx(t), `SELECT state FROM effect_slot WHERE slot_key = $1 AND slot_epoch = $2`, slot, epoch).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func (w *slotWorld) countFindings(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM effect_slot_finding`).Scan(&n); err != nil {
		t.Fatalf("effect_slot_finding: %v", err)
	}
	return n
}

// A921 (SR and Codex on noema#1181): the releasing decision must cite the very finding that is stored with the release. The decision's `evidence_finding_ref` (decision-record.v3) is read from the signed
// document Trust stored; a decision that cites no finding, or another one, releases nothing, even when the finding passed is a real finding of this slot.
func TestEffectSlotReleaseNeedsTheDecisionsEvidenceFindingRefToEqualTheStoredFinding(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	if err := w.finding(w.outA, t, "fnd_2", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	w.newDecisionRef(t, "dec_none", "grt_none", "slot_1", 1, "")
	w.newDecisionRef(t, "dec_other", "grt_other", "slot_1", 1, "fnd_2")
	w.newDecisionRef(t, "dec_ok", "grt_ok", "slot_1", 1, "fnd_1")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_none", "dec_none", "fnd_1"), "23", "a decision that cites no finding")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_other", "dec_other", "fnd_1"), "23", "a decision that cites another finding than the one stored")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("a refused release leaves the slot held: %s", st)
	}
	if err := w.release(w.execA, t, "slot_1", 1, "grt_ok", "dec_ok", "fnd_1"); err != nil {
		t.Fatalf("a decision that cites the stored finding releases: %v", err)
	}
	var got string
	if err := w.admin.QueryRow(ctx(t), `SELECT release_finding_id FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&got); err != nil || got != "fnd_1" {
		t.Fatalf("the finding stored with the release is the one the decision cites: %q %v", got, err)
	}
}

// A921, A890: the release must match the slot's own key and epoch. The releasing grant's `slot_key` (decision-grant.v2) must equal the slot's key, and the finding (bound to the key and the epoch
// of one slot) must be the one the decision cites, so a grant, a decision or a finding of another slot or another epoch releases nothing. A grant with no slot key is refused (fail closed).
func TestEffectSlotReleaseNeedsTheReleasingGrantsSlotKeyAndTheSlotsEpoch(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	slotInUnknown(t, w, "slot_2")
	for _, f := range []struct{ id, slot string }{{"fnd_1", "slot_1"}, {"fnd_2", "slot_2"}} {
		if err := w.finding(w.outA, t, f.id, f.slot, 1); err != nil {
			t.Fatal(err)
		}
	}
	w.newDecisionRef(t, "dec_nokey", "grt_nokey", "", 1, "fnd_1")
	w.newDecisionRef(t, "dec_other", "grt_other", "slot_2", 1, "fnd_1")
	w.newDecisionRef(t, "dec_ok", "grt_ok", "slot_1", 1, "fnd_1")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_nokey", "dec_nokey", "fnd_1"), "23", "a grant that names no slot key")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_other", "dec_other", "fnd_1"), "23", "a grant whose slot key is another slot's")
	if err := w.release(w.execA, t, "slot_1", 1, "grt_ok", "dec_ok", "fnd_1"); err != nil {
		t.Fatalf("a grant of this slot's key releases it: %v", err)
	}
	// epoch 2 of slot_1: the epoch-1 finding and the decision that cites it release nothing of epoch 2, even with the right slot key
	if r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_slot_1", "grt_e2", "dec_1"); err != nil || r.Epoch != 2 {
		t.Fatalf("epoch 2 is reserved after the release: %+v %v", r, err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if err := w.advance(w.execA, t, "slot_1", 2, to); err != nil {
			t.Fatal(err)
		}
	}
	w.newDecisionRef(t, "dec_e1", "grt_e1", "slot_1", 2, "fnd_1")
	wantCode(t, w.release(w.execA, t, "slot_1", 2, "grt_e1", "dec_e1", "fnd_1"), "23", "the finding and the decision of epoch 1 release nothing of epoch 2")
	if st := w.state(t, "slot_1", 2); st != "UNKNOWN" {
		t.Fatalf("epoch 2 stays held: %s", st)
	}
}

// A921: a spend inside a savepoint is refused. The same-transaction check reads the grant_spend row's xmin; a spend made inside a savepoint belongs to a subtransaction, so its row does not carry
// the top transaction's id, and neither a release nor a reservation is accepted there (fail closed; the caller spends in the transaction itself).
func TestEffectSlotASpendInsideASavepointIsRefused(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	w.newDecisionRef(t, "dec_new", "grt_new", "slot_1", 1, "fnd_1")
	wantCode(t, w.releaseInSavepoint(w.execA, t, "slot_1", 1, "grt_new", "dec_new", "fnd_1"), "23", "a release whose grant was spent inside a savepoint")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("a refused release leaves the slot held: %s", st)
	}
	w.newGrant(t, "ten_a", "dec_2", "grt_sp", "slot_sp")
	tx, err := w.execA.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `SAVEPOINT spend`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = 'grt_sp'`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx(t), `SELECT * FROM effect_slot_reserve('slot_sp', $1, 'lk_sp', 'grt_sp', 'dec_2')`, revCap)
	wantCode(t, err, "23", "a reservation whose grant was spent inside a savepoint")
}

// A921: VERIFY_BY_KEY is an internal typed result of the reservation, not a contract error code: no version of the errors contract names it, and the reserve function returns it as a result, never raises it.
func TestEffectSlotVerifyByKeyIsAnInternalResultAndNotAContractErrorCode(t *testing.T) {
	files, err := filepath.Glob("../../../../contracts/schemas/errors.v*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("the errors contract files: %v %v", files, err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "VERIFY_BY_KEY") {
			t.Fatalf("%s names VERIFY_BY_KEY: it is an internal typed result (A921)", f)
		}
	}
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_slot_1", "grt_again", "dec_2")
	if err != nil || r.Result != "VERIFY_BY_KEY" {
		t.Fatalf("the same key on an UNKNOWN slot gets the typed result, not an error: %+v %v", r, err)
	}
}

// A944 (amends A921; Codex on noema#1181): a release also compares the releasing grant's `slot_epoch` with the slot's epoch. The member is read from the stored grant document, like `slot_key`; a grant
// with no `slot_epoch`, or with another epoch than the slot's, releases nothing (fail closed), even when its key is the slot's and the decision cites the stored finding.
func TestEffectSlotReleaseNeedsTheReleasingGrantsSlotEpochToEqualTheSlotsEpoch(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	w.newDecisionRef(t, "dec_noepoch", "grt_noepoch", "slot_1", 0, "fnd_1")
	w.newDecisionRef(t, "dec_wrong", "grt_wrong", "slot_1", 2, "fnd_1")
	w.newDecisionRef(t, "dec_ok", "grt_ok", "slot_1", 1, "fnd_1")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_noepoch", "dec_noepoch", "fnd_1"), "23", "a grant that names no slot epoch")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_wrong", "dec_wrong", "fnd_1"), "23", "a grant whose slot epoch is another epoch's")
	if st := w.state(t, "slot_1", 1); st != "UNKNOWN" {
		t.Fatalf("a refused release leaves the slot held: %s", st)
	}
	if err := w.release(w.execA, t, "slot_1", 1, "grt_ok", "dec_ok", "fnd_1"); err != nil {
		t.Fatalf("a grant of this slot's key and epoch releases it: %v", err)
	}
}

// A921, A944: the epoch is also matched through the finding. A finding is bound to one (slot_key, slot_epoch); the decision cites it; so the epoch-1 finding releases nothing of epoch 2, even when the
// releasing grant names epoch 2 and the slot's key. (SR lists this test as missing on noema#1181.)
func TestEffectSlotReleaseMatchesTheSlotsEpochThroughTheFinding(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	w.released(t, "slot_1", 1, "fnd_1", "dec_r1", "grt_r1")
	if r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_slot_1", "grt_e2", "dec_1"); err != nil || r.Epoch != 2 {
		t.Fatalf("epoch 2 is reserved after the release: %+v %v", r, err)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		if err := w.advance(w.execA, t, "slot_1", 2, to); err != nil {
			t.Fatal(err)
		}
	}
	w.newDecisionRef(t, "dec_e2", "grt_e2b", "slot_1", 2, "fnd_1") // the grant names epoch 2; the finding it cites is epoch 1's
	wantCode(t, w.release(w.execA, t, "slot_1", 2, "grt_e2b", "dec_e2", "fnd_1"), "23", "an epoch-1 finding releases nothing of epoch 2")
	if st := w.state(t, "slot_1", 2); st != "UNKNOWN" {
		t.Fatalf("epoch 2 stays held: %s", st)
	}
	if err := w.finding(w.outA, t, "fnd_2", "slot_1", 2); err != nil {
		t.Fatal(err)
	}
	w.newDecisionRef(t, "dec_e2ok", "grt_e2ok", "slot_1", 2, "fnd_2")
	if err := w.release(w.execA, t, "slot_1", 2, "grt_e2ok", "dec_e2ok", "fnd_2"); err != nil {
		t.Fatalf("the epoch-2 finding releases epoch 2: %v", err)
	}
}

// A944 (Codex thread 4814123297 on noema#1181): a reservation needs the grant's `slot_key` to equal the slot key. A grant with no slot key, or with another slot's, takes no slot, and a retry of the same
// holder under a new grant must name the key too.
func TestEffectSlotReserveNeedsTheGrantsSlotKeyToEqualTheSlotKey(t *testing.T) {
	w := newSlotWorld(t)
	w.newGrant(t, "ten_a", "dec_1", "grt_nokey", "")
	w.newGrant(t, "ten_a", "dec_2", "grt_other", "slot_2")
	wantCodeOnReserve := func(grant, decision, what string) {
		t.Helper()
		_, err := w.spendAndReserve(t, w.execA, true, "slot_1", revCap, "lk_1", grant, decision)
		wantCode(t, err, "23", what)
	}
	wantCodeOnReserve("grt_nokey", "dec_1", "a grant that names no slot key")
	wantCodeOnReserve("grt_other", "dec_2", "a grant whose slot key is another slot's")
	if n := w.rows(t, "slot_1"); n != 0 {
		t.Fatalf("a refused reservation writes nothing: %d rows", n)
	}
	if r, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_ok", "dec_1"); err != nil || r.Result != "RESERVED" {
		t.Fatalf("a grant of this slot's key reserves it: %+v %v", r, err)
	}
	// a retry of the same holder (the slot is still RESERVED) under a grant that does not name the key keeps the old grant
	w.newGrant(t, "ten_a", "dec_2", "grt_retry_nokey", "")
	_, err := w.spendAndReserve(t, w.execA, true, "slot_1", revCap, "lk_1", "grt_retry_nokey", "dec_2")
	wantCode(t, err, "23", "a retry whose grant names no slot key")
	var last string
	if err := w.admin.QueryRow(ctx(t), `SELECT last_grant_id FROM effect_slot WHERE slot_key = 'slot_1' AND slot_epoch = 1`).Scan(&last); err != nil || last != "grt_ok" {
		t.Fatalf("the holder's grant is unchanged by a refused retry: %q %v", last, err)
	}
}

// A944: effect_slot_advance allows only RESERVED to DISPATCHED, and DISPATCHED to APPLIED or UNKNOWN, and only by the holding grant (the slot's last grant). Any other arrow, and any other grant, is refused.
func TestEffectSlotAdvanceIsByTheHoldingGrantAndAlongTheThreeArrowsOnly(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, "DISPATCHED", "grt_other"), "23", "a grant that does not hold the slot")
	wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, "DISPATCHED", "grt_nope"), "23", "a made-up grant")
	for _, to := range []string{"APPLIED", "UNKNOWN", "RESERVED", "RELEASED"} {
		wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, to, "grt_1"), "23", "RESERVED to "+to)
	}
	if err := w.advanceBy(w.execA, t, "slot_1", 1, "DISPATCHED", "grt_1"); err != nil {
		t.Fatalf("the holding grant dispatches: %v", err)
	}
	wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, "APPLIED", "grt_other"), "23", "another grant cannot apply the slot")
	for _, to := range []string{"RESERVED", "DISPATCHED", "RELEASED"} {
		wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, to, "grt_1"), "23", "DISPATCHED to "+to)
	}
	if err := w.advanceBy(w.execA, t, "slot_1", 1, "UNKNOWN", "grt_1"); err != nil {
		t.Fatalf("the holding grant records an unknown outcome: %v", err)
	}
	for _, to := range []string{"APPLIED", "DISPATCHED", "RESERVED", "RELEASED"} {
		wantCode(t, w.advanceBy(w.execA, t, "slot_1", 1, to, "grt_1"), "23", "UNKNOWN to "+to+": only a release on a finding, or a verdict, leaves UNKNOWN")
	}
	if _, err := w.reserve(t, w.execA, "slot_2", revCap, "lk_2", "grt_2", "dec_1"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"DISPATCHED", "APPLIED"} {
		if err := w.advanceBy(w.execA, t, "slot_2", 1, to, "grt_2"); err != nil {
			t.Fatalf("RESERVED, DISPATCHED, APPLIED by the holding grant: %s: %v", to, err)
		}
	}
	for _, to := range []string{"RESERVED", "DISPATCHED", "UNKNOWN", "RELEASED"} {
		wantCode(t, w.advanceBy(w.execA, t, "slot_2", 1, to, "grt_2"), "23", "APPLIED is final: to "+to)
	}
	wantCode(t, w.advanceBy(w.execB, t, "slot_2", 1, "DISPATCHED", "grt_2"), "P0002", "another tenant's login finds no such slot")
}

// Codex P1 on noema#1181 (A944, INV-37): dispatch advancement is a one-winner claim. Concurrent retries of one holder that all hold the same grant call the advance to DISPATCHED together; exactly
// one succeeds, and every other one is refused (the arrow RESERVED to DISPATCHED is taken once), so only one caller may send the write. This passes at the first A944 green head: it is a regression guard.
func TestEffectSlotConcurrentAdvanceToDispatchedHasExactlyOneWinner(t *testing.T) {
	w := newSlotWorld(t)
	if _, err := w.reserve(t, w.execA, "slot_1", revCap, "lk_1", "grt_1", "dec_1"); err != nil {
		t.Fatal(err)
	}
	const callers = 8
	errs := make([]error, callers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = w.advanceBy(w.execA, t, "slot_1", 1, "DISPATCHED", "grt_1")
		}(i)
	}
	close(start)
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("exactly one caller wins the advance to DISPATCHED, got %d (errors: %v)", won, errs)
	}
	if st := w.state(t, "slot_1", 1); st != "DISPATCHED" {
		t.Fatalf("the slot is DISPATCHED once: %s", st)
	}
}

// EXE-05, the evidence of the CONFLICT block in status/EXE-05.md (PERD 30.2 row 3; A944, A1005; INV-37). The retry of a write that verifiably did not happen needs one new grant to release the slot and take
// it again in its one spend. The release takes only a grant that names the slot's epoch; the reservation that follows is the next epoch, which the spend refuses for that grant (A1005). A grant that
// names the next epoch releases nothing. So today no grant can be the retry's. When a ruling settles it, this test changes with it.
func TestNoOneGrantCanReleaseASlotAndTakeItAgain(t *testing.T) {
	w := newSlotWorld(t)
	slotInUnknown(t, w, "slot_1")
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatal(err)
	}
	w.newDecisionRef(t, "dec_next", "grt_next", "slot_1", 2, "fnd_1")
	wantCode(t, w.release(w.execA, t, "slot_1", 1, "grt_next", "dec_next", "fnd_1"), "23", "a grant that names the epoch it would reserve")
	w.newDecisionRef(t, "dec_same", "grt_same", "slot_1", 1, "fnd_1")
	tx, err := w.execA.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_'||grant_id, 1, now() FROM decision_grant WHERE grant_id = 'grt_same'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT effect_slot_release('slot_1', 1, 'grt_same', 'dec_same', 'fnd_1')`); err != nil {
		t.Fatalf("the release by a grant of the slot's epoch: %v", err)
	}
	var epoch, signed int
	if err := tx.QueryRow(ctx(t), `SELECT r.slot_epoch, (g.json ->> 'slot_epoch')::int FROM effect_slot_reserve('slot_1', $1, 'lk_slot_1', 'grt_same', 'dec_same') r, decision_grant g WHERE g.grant_id = 'grt_same'`, revCap).Scan(&epoch, &signed); err != nil {
		t.Fatal(err)
	}
	if epoch != 2 || signed != 1 {
		t.Fatalf("reserved epoch %d with a grant of epoch %d; want 2 and 1, which the spend refuses (A1005)", epoch, signed)
	}
}
