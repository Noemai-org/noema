package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func mustExecute(t *testing.T, w *world, grantID string) controller.Outcome {
	t.Helper()
	out, err := w.ctl.Execute(ctx(t), tenant, grantID)
	if err != nil {
		t.Fatalf("execute %s: %v", grantID, err)
	}
	return out
}

func verifyChain(t *testing.T, w *world) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), w.admin, tenant); err != nil {
		t.Fatalf("the Record does not verify: %v", err)
	}
}

// PERD 27.1 E1 to E11 against Postgres: one grant, one spend, one dispatch, one signed receipt, the events in order,
// the Outcome verification enqueued, and the chain intact. REQ-EXE-001, REQ-EXE-002, REQ-AUD-001, REQ-AUD-002.
func TestACleanRunThroughPostgres(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	out := mustExecute(t, w, g.GrantID)
	if out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged || out.Receipt.Attempt != 1 {
		t.Fatalf("outcome %+v", out)
	}
	want := []string{"REVALIDATION_PASSED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT"}
	if got := w.events(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("record events %v, want %v", got, want)
	}
	verifyChain(t, w)
	for q, want := range map[string]int{
		`SELECT count(*) FROM grant_spend`: 1,
		`SELECT count(*) FROM execution_receipt WHERE execution_state = 'ACKNOWLEDGED' AND raw_status = 'ACK_2XX:201'`:   1,
		`SELECT count(*) FROM decision_grant WHERE status = 'SPENT'`:                                                     1,
		`SELECT count(*) FROM idempotency_record WHERE status = 'RECEIPTED' AND attempt = 1 AND external_ref = 'CASE-1'`: 1,
		`SELECT count(*) FROM outbox_event WHERE topic = 'outcome.verify' AND dispatched_at IS NULL`:                     1,
		`SELECT count(*) FROM recovery_request`:                                                                          0,
		// PERD v1.17 section 32.1: Execution is the emitter, and no authenticated person caused these events, so the principal is its own identity.
		`SELECT count(*) FROM record_event WHERE written_by = 'core-execution' AND actor = 'core-execution' AND schema_version = '3.0'`: 4,
		`SELECT count(*) FROM record_event WHERE written_by <> 'core-execution' OR actor <> 'core-execution'`:                           0,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	if w.target.count() != 1 || !w.target.seenSpent[0] {
		t.Fatalf("dispatches %d, committed-before-dispatch %v; want 1 and [true]", w.target.count(), w.target.seenSpent)
	}
	// REQ-EXE-002 acceptance: a committed idempotency record exists with created_at < dispatched_at.
	if n := w.count(t, `SELECT count(*) FROM idempotency_record ir JOIN execution_receipt r ON r.idempotency_key = ir.idempotency_key WHERE ir.created_at < r.dispatched_at`); n != 1 {
		t.Fatalf("idempotency_record.created_at is not before dispatched_at (%d)", n)
	}
	// The stored receipt is the document the controller signed, with its signature.
	var state, ack string
	if err := w.admin.QueryRow(ctx(t), `SELECT json->>'execution_state', json->>'external_ack' FROM execution_receipt`).Scan(&state, &ack); err != nil || state != "ACKNOWLEDGED" || ack != "CASE-1" {
		t.Fatalf("stored receipt: %q %q %v", state, ack, err)
	}
}

// REQ-EXE-001 acceptance: 100 concurrent spends of one grant produce exactly one dispatch (real goroutines, real Postgres).
func TestHundredConcurrentExecutesOfOneGrantDispatchOnce(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	replays, receipts, errs := 0, 0, 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				errs++
			case out.Replayed:
				replays++
			case out.Receipt != nil:
				receipts++
			}
		}()
	}
	wg.Wait()
	if w.target.count() != 1 || receipts != 1 {
		t.Fatalf("dispatches %d, receipts %d (replays %d, errors %d); want 1 and 1", w.target.count(), receipts, replays, errs)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM grant_spend`:                                   1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`: 1,
		`SELECT count(*) FROM execution_receipt`:                             1,
		`SELECT count(*) FROM outbox_event WHERE topic = 'outcome.verify'`:   1,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
	t.Logf("100 concurrent executes: 1 dispatch, %d replays, %d errors (nothing was dispatched for them)", replays, errs)
}

// REQ-EXE-001: a void grant records GRANT_VOIDED, one RecoveryRequest and one outbox event, once; it is never spent later.
func TestAVoidGrantRaisesOneRecoveryRequestAndNeverDispatches(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1, func(g *controller.Grant) { g.ExpiresAt = "2026-10-27T08:00:00Z" })
	for i := 0; i < 2; i++ {
		out := mustExecute(t, w, g.GrantID)
		if out.Void != controller.VoidExpired && !out.Replayed {
			t.Fatalf("run %d: outcome %+v, want EXPIRED then a replay", i, out)
		}
	}
	if w.target.count() != 0 {
		t.Fatal("a void grant was dispatched")
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM decision_grant WHERE status = 'VOID'`:                                           1,
		`SELECT count(*) FROM recovery_request WHERE reason = 'EXPIRED' AND status = 'OPEN'`:                  1,
		`SELECT count(*) FROM outbox_event WHERE topic = 'recovery.requested'`:                                1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND body->>'reason' = 'EXPIRED'`: 1,
		`SELECT count(*) FROM grant_spend`:                                                                    0,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
}

// INV-03: a grant that is already void is never spent, even if it still passes every check before E8.
func TestAVoidGrantThatPassesTheChecksIsNeverSpent(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Void(ctx(t), g, controller.VoidStateChanged, nil); err != nil {
		t.Fatal(err)
	}
	out := mustExecute(t, w, g.GrantID)
	if !out.Replayed || w.target.count() != 0 {
		t.Fatalf("outcome %+v, dispatches %d; want a replay and no dispatch", out, w.target.count())
	}
	if w.count(t, `SELECT count(*) FROM grant_spend`) != 0 || w.count(t, `SELECT count(*) FROM decision_grant WHERE status = 'VOID'`) != 1 {
		t.Fatal("a void grant was spent")
	}
}

// The sweeper's input is only attempts without a receipt.
func TestDispatchingIsEmptyOnceEveryAttemptHasAReceipt(t *testing.T) {
	w := newWorld(t)
	mustExecute(t, w, w.issue(t, 1).GrantID)
	if left, err := w.led.Dispatching(ctx(t), tenant); err != nil || len(left) != 0 {
		t.Fatalf("dispatching lists %+v (%v) although the attempt has its receipt", left, err)
	}
}

// REQ-EXE-008: the kill switch is read inside the spend transaction. Flipped between E6 and E8, nothing is spent or dispatched.
func TestKillSwitchFlippedBetweenE6AndE8VoidsTheGrant(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.bind.onE6 = func() {
		if _, err := w.admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenant); err != nil {
			t.Error(err)
		}
	}
	out := mustExecute(t, w, g.GrantID)
	if out.Void != controller.VoidWritesDisabled || w.target.count() != 0 {
		t.Fatalf("outcome %+v, dispatches %d; want WRITES_DISABLED and none", out, w.target.count())
	}
	if w.count(t, `SELECT count(*) FROM grant_spend`) != 0 || w.count(t, `SELECT count(*) FROM idempotency_record`) != 0 {
		t.Fatal("a disabled spend left rows behind")
	}
	// With the switch already on, E6 voids the grant before E7.
	w2 := newWorld(t)
	if _, err := w2.admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true`); err != nil {
		t.Fatal(err)
	}
	g2 := w2.issue(t, 1)
	if out := mustExecute(t, w2, g2.GrantID); out.Void != controller.VoidWritesDisabled || w2.target.count() != 0 {
		t.Fatalf("with the switch on: %+v", out)
	}
}

// EC-E09, REQ-EXE-006: a crash after the spend and before the receipt leaves a DISPATCHING attempt; the sweeper
// writes an OUTCOME_UNKNOWN receipt, never dispatches, and writes nothing the second time.
func TestCrashAfterSpendIsSweptToOutcomeUnknownWithoutADispatch(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			return controller.ErrCrash
		}
		return nil
	}
	if _, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); !errors.Is(err, controller.ErrCrash) {
		t.Fatalf("err %v, want the injected crash", err)
	}
	w.ctl.Boundary = nil
	pending, err := w.led.Dispatching(ctx(t), tenant)
	if err != nil || len(pending) != 1 || pending[0].GrantID != g.GrantID || pending[0].Attempt != 1 || pending[0].CorrelationID != corr {
		t.Fatalf("dispatching: %+v, %v", pending, err)
	}
	if n, err := w.ctl.Recover(ctx(t), tenant); err != nil || n != 1 {
		t.Fatalf("recover wrote %d (%v), want 1", n, err)
	}
	if left, err := w.led.Dispatching(ctx(t), tenant); err != nil || len(left) != 0 {
		t.Fatalf("after the sweep, dispatching still lists %+v (%v)", left, err)
	}
	if n, err := w.ctl.Recover(ctx(t), tenant); err != nil || n != 0 {
		t.Fatalf("second recover wrote %d (%v), want 0", n, err)
	}
	if w.target.count() != 0 {
		t.Fatal("the sweeper or the crash dispatched")
	}
	if out := mustExecute(t, w, g.GrantID); !out.Replayed {
		t.Fatalf("a spent grant executed again: %+v", out)
	}
	if got := w.count(t, `SELECT count(*) FROM execution_receipt WHERE execution_state = 'OUTCOME_UNKNOWN' AND raw_status = 'SWEEPER_NO_RECEIPT'`); got != 1 {
		t.Fatalf("sweeper receipts = %d, want 1", got)
	}
	verifyChain(t, w)
}

// EC-E16, PERD 32.4: if the Record append fails, the spend fails with it and nothing is dispatched.
func TestAFailedRecordAppendFailsTheSpend(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.led.Rec = &chain.Appender{Clock: w.clk, IDs: failingIDs{after: 1, real: w.ids, n: new(int)}, Signers: w.led.Rec.Signers} // REVALIDATION_PASSED succeeds, GRANT_SPENT's append fails
	_, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err == nil {
		t.Fatal("Execute succeeded although the Record could not be written")
	}
	if w.target.count() != 0 {
		t.Fatal("something was dispatched without its Record events")
	}
	for _, q := range []string{`SELECT count(*) FROM grant_spend`, `SELECT count(*) FROM idempotency_record`, `SELECT count(*) FROM decision_grant WHERE status <> 'ISSUED'`} {
		if got := w.count(t, q); got != 0 {
			t.Errorf("%s = %d after a failed append, want 0", q, got)
		}
	}
	if got := w.events(t); !reflect.DeepEqual(got, []string{"REVALIDATION_PASSED"}) {
		t.Fatalf("record events %v, want only REVALIDATION_PASSED", got)
	}
}

type failingIDs struct {
	after int
	real  interface{ ID(string) (string, error) }
	n     *int
}

func (f failingIDs) ID(prefix string) (string, error) {
	if prefix == "recev" {
		*f.n++
		if *f.n > f.after {
			return "", errors.New("injected: the Record cannot allocate an event ID")
		}
	}
	return f.real.ID(prefix)
}

// AGENT-08, PERD 27.2: a retry under a new grant keeps the key and increments the attempt.
func TestRetryUnderANewGrantKeepsTheKeyAndIncrementsTheAttempt(t *testing.T) {
	w := newWorld(t)
	w.target.answer = controller.TransportResult{Class: controller.TransportTimeout}
	g1 := w.issue(t, 1)
	first := mustExecute(t, w, g1.GrantID)
	if first.Receipt == nil || first.Receipt.State != controller.StateOutcomeUnknown {
		t.Fatalf("first attempt: %+v", first)
	}
	w.target.answer = controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: "CASE-1", RawCode: "409:DUPLICATE"}
	g2 := w.issue(t, 2)
	second := mustExecute(t, w, g2.GrantID)
	if second.Receipt == nil || second.Receipt.Attempt != 2 || second.Receipt.IdempotencyKey != first.Receipt.IdempotencyKey || second.Receipt.State != controller.StateAcknowledged {
		t.Fatalf("second attempt: %+v", second)
	}
	if w.count(t, `SELECT count(*) FROM idempotency_record WHERE attempt = 2 AND status = 'RECEIPTED' AND external_ref = 'CASE-1'`) != 1 {
		t.Fatal("the idempotency record did not move to attempt 2")
	}
	if w.target.count() != 2 {
		t.Fatalf("dispatches %d, want 2 (one per grant)", w.target.count())
	}
	verifyChain(t, w)
}

// EC-E06, REQ-EXE-002 security: the same key with other parameters is never dispatched, raises a security event and voids the grant.
func TestKeyCollisionRaisesASecurityEventAndVoidsTheGrant(t *testing.T) {
	w := newWorld(t)
	first := mustExecute(t, w, w.issue(t, 1).GrantID)
	if first.Receipt == nil {
		t.Fatalf("setup: %+v", first)
	}
	w.bind.params = map[string]any{"transaction_ref": "TX1", "reason_code": "CUSTOMER_DISPUTE_UNRECOGNIZED", "epoch": int64(1), "priority": "HIGH"}
	g2 := w.issue(t, 2)
	out := mustExecute(t, w, g2.GrantID)
	if out.Void != controller.VoidBindingMismatch {
		t.Fatalf("outcome %+v, want a void grant with BINDING_MISMATCH", out)
	}
	if w.target.count() != 1 {
		t.Fatalf("dispatches %d, want only the first", w.target.count())
	}
	if w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT' AND body->>'kind' = 'IDEMPOTENCY_COLLISION'`) != 1 {
		t.Fatal("no IDEMPOTENCY_COLLISION security event on the Record")
	}
	if w.count(t, `SELECT count(*) FROM grant_spend`) != 1 || w.count(t, `SELECT count(*) FROM recovery_request WHERE reason = 'BINDING_MISMATCH'`) != 1 {
		t.Fatal("the colliding grant was spent, or no RecoveryRequest was raised")
	}
	verifyChain(t, w)
}

// E11: the first receipt for a grant and attempt wins; a second writer changes nothing and appends nothing.
func TestCompleteIsFirstWriterWins(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	out := mustExecute(t, w, g.GrantID)
	again := *out.Receipt
	again.ReceiptID = "rcp_01OTHERWRITER00000000000A"
	// The second writer's receipt is genuine (signed by the same ring): it loses only because the first one is already stored.
	var err error
	again.Sig.KeyID, again.Sig.Value, again.SignedJCS, err = w.ring.SignReceipt(context.Background(), again.Document())
	if err != nil {
		t.Fatal(err)
	}
	ok, err := w.led.Complete(ctx(t), again)
	if err != nil || ok {
		t.Fatalf("second Complete = %v, %v; want false, nil", ok, err)
	}
	// The same receipt with only its ID changed keeps the first receipt's signature, which no longer matches: the database refuses it (NS001).
	forged := *out.Receipt
	forged.ReceiptID = "rcp_01FORGEDWRITER0000000000B"
	if ok, err := w.led.Complete(ctx(t), forged); ok || err == nil || !strings.Contains(err.Error(), "NS001") {
		t.Fatalf("a receipt whose ID was changed under the old signature: %v, %v; want a refusal with NS001", ok, err)
	}
	for q, want := range map[string]int{`SELECT count(*) FROM execution_receipt`: 1, `SELECT count(*) FROM record_event WHERE event_type = 'RECEIPT'`: 1,
		`SELECT count(*) FROM outbox_event WHERE topic = 'outcome.verify'`: 1} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
}

// Load: a grant that does not exist, belongs to another tenant, or carries a field the controller does not know is an error.
func TestLoadRefusesMissingForeignAndUnknownFieldGrants(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if sg, err := w.led.Load(ctx(t), tenant, g.GrantID); err != nil || sg.Grant.GrantID != g.GrantID || sg.Sig.KeyID != keyID {
		t.Fatalf("load: %+v %v", sg, err)
	}
	if _, err := w.led.Load(ctx(t), tenant, "grt_9999"); err == nil {
		t.Fatal("a missing grant loaded")
	}
	if _, err := w.led.Load(ctx(t), "ten_bb", g.GrantID); err == nil {
		t.Fatal("a grant loaded under another tenant")
	}
	if _, err := w.admin.Exec(ctx(t), `ALTER TABLE decision_grant DISABLE TRIGGER decision_grant_guard`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE decision_grant SET json = json || '{"surprise": 1}'::jsonb`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.led.Load(ctx(t), tenant, g.GrantID); err == nil {
		t.Fatal("a grant with an unknown field loaded")
	}
}

// Every method needs a context with a deadline (AGENTS.md section 7).
func TestLedgerMethodsNeedADeadline(t *testing.T) {
	w := newWorld(t)
	bg := context.Background()
	if _, err := w.led.Load(bg, tenant, "grt_1"); err == nil {
		t.Error("Load accepted no deadline")
	}
	if _, err := w.led.Spend(bg, controller.SpendCommand{}); err == nil {
		t.Error("Spend accepted no deadline")
	}
	if err := w.led.Void(bg, controller.Grant{}, controller.VoidExpired, nil); err == nil {
		t.Error("Void accepted no deadline")
	}
	if _, err := w.led.Complete(bg, controller.Receipt{}); err == nil {
		t.Error("Complete accepted no deadline")
	}
	if _, err := w.led.Dispatching(bg, tenant); err == nil {
		t.Error("Dispatching accepted no deadline")
	}
	if _, err := w.led.WritesEnabled(bg, tenant); err == nil {
		t.Error("WritesEnabled accepted no deadline")
	}
	if err := w.led.Append(bg, tenant); err == nil {
		t.Error("Append accepted no deadline")
	}
}

// PERD 27.1, REQ-EXE-003, record-event.v3 GrantVoidReason: every void reason reaches the Record and the RecoveryRequest exactly as the
// controller holds it, kept distinct from the others. Eight are voided before any write. REJECTED_STALE_VERSION is voided after the
// one write, by the target's refusal of the version (REQ-EXE-004, EXE-04): the dispatch happened, the receipt says so, and the void
// is recorded in the same transaction as the receipt.
func TestEveryVoidReasonReachesTheRecordAsWritten(t *testing.T) {
	type scenario struct {
		reason  controller.VoidReason
		setup   func(w *world, g controller.Grant)
		grant   []func(*controller.Grant)
		receipt controller.ExecutionState // set when the grant is voided by its receipt, after the one dispatch
	}
	tamper := func(w *world, g controller.Grant) {
		conn, err := w.admin.Acquire(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx(t), `UPDATE decision_grant SET json = jsonb_set(json, '{plan_step}', '9') WHERE grant_id = $1`, g.GrantID); err != nil {
			t.Fatal(err)
		}
	}
	cases := []scenario{
		{reason: controller.VoidSignatureInvalid, setup: tamper},
		{reason: controller.VoidExpired, grant: []func(*controller.Grant){func(g *controller.Grant) { g.ExpiresAt = "2026-10-27T08:00:00Z" }}},
		{reason: controller.VoidIntentSuperseded, setup: func(w *world, _ controller.Grant) { w.bind.intentHash = "sha256:" + fmt.Sprintf("%064d", 7) }},
		{reason: controller.VoidPolicySuperseded, setup: func(w *world, _ controller.Grant) { w.bind.denied = true }},
		{reason: controller.VoidBindingMismatch, setup: func(w *world, _ controller.Grant) { w.bind.params = map[string]any{"transaction_ref": "TX9"} }},
		{reason: controller.VoidWritesDisabled, setup: func(w *world, _ controller.Grant) {
			if _, err := w.admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true`); err != nil {
				t.Fatal(err)
			}
		}},
		{reason: controller.VoidStateChanged, setup: func(w *world, _ controller.Grant) { w.ctl.Reval = reval{pass: false} }},
		{reason: controller.VoidRevalidationFailed, setup: func(w *world, _ controller.Grant) { w.ctl.Reval = reval{err: errors.New("the read could not be made")} }},
		{reason: controller.VoidTargetVersionStale, receipt: controller.StateRejectedStaleVersion, setup: func(w *world, _ controller.Grant) {
			w.target.answer = controller.TransportResult{Class: controller.TransportVersionConflict, RawCode: "409"}
		}},
	}
	seen := map[string]bool{}
	for _, c := range cases {
		t.Run(string(c.reason), func(t *testing.T) {
			w := newWorld(t)
			g := w.issue(t, 1, c.grant...)
			if c.setup != nil {
				c.setup(w, g)
			}
			out := mustExecute(t, w, g.GrantID)
			wantDispatches := 0
			if c.receipt != "" {
				wantDispatches = 1
				if out.Void != "" || out.Receipt == nil || out.Receipt.State != c.receipt {
					t.Fatalf("outcome %+v, want a %s receipt", out, c.receipt)
				}
			} else if out.Void != c.reason {
				t.Fatalf("outcome %+v, want the grant void with %s", out, c.reason)
			}
			if got := w.target.count(); got != wantDispatches {
				t.Fatalf("%d dispatches, want %d", got, wantDispatches)
			}
			if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND body->>'reason' = $1 AND payload->>'reason' = $1`, string(c.reason)); got != 1 {
				t.Fatalf("GRANT_VOIDED with reason %s on the Record: %d, want 1", c.reason, got)
			}
			if got := w.count(t, `SELECT count(*) FROM recovery_request WHERE reason = $1`, string(c.reason)); got != 1 {
				t.Fatalf("RecoveryRequest with reason %s: %d, want 1", c.reason, got)
			}
			verifyChain(t, w)
			seen[string(c.reason)] = true
		})
	}
	if len(seen) != len(chain.GrantVoidReasons()) {
		t.Fatalf("covered %d reasons, the Record accepts %d: %v", len(seen), len(chain.GrantVoidReasons()), chain.GrantVoidReasons())
	}
}

// RCV-02 (REQ-RCV-003, Architect ruling A3): DISPATCH_ATTEMPTED carries the capability and the target of the grant it spends, so the
// dispatch budget can be counted from the Record by tenant_id, correlation_id, capability and target_ref.
func TestDispatchAttemptedCarriesTheBudgetKey(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	mustExecute(t, w, g.GrantID)
	n := w.count(t, fmt.Sprintf(`SELECT count(*) FROM record_event
		WHERE event_type = 'DISPATCH_ATTEMPTED' AND payload::jsonb->>'capability' = '%s' AND payload::jsonb->>'target_ref' = '%s'`, g.CapabilityID, g.TargetRef))
	if n != 1 {
		t.Fatalf("DISPATCH_ATTEMPTED events carrying capability %q and target_ref %q: %d, want 1", g.CapabilityID, g.TargetRef, n)
	}
}

// Ruling A117 (the Architect, 10 Nov 2026): DISPATCH_ATTEMPTED names the capability once, as "capability" (the execution-limits budget key). The reconstruction
// reads that key and outputs it as capability_id; the event carries no second name for it. REQ-RCV-003, REQ-AUD-003.
func TestDispatchAttemptedNamesTheCapabilityOnlyAsCapability(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	mustExecute(t, w, g.GrantID)
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED' AND payload::jsonb ? 'capability_id'`); n != 0 {
		t.Fatalf("%d DISPATCH_ATTEMPTED events carry a capability_id key, want none (A117)", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED' AND payload::jsonb ? 'capability'`); n != 1 {
		t.Fatalf("%d DISPATCH_ATTEMPTED events carry a capability key, want 1", n)
	}
}

// REC-20 (A1154, A1182; REQ-EXE-003, REQ-EXE-010, REQ-AUD-001; INV-03; AGENT-08; record-event.v4 minor 4.5, OD-P-191; SYNTHETIC): both of Execution's refusal paths write one contract-defined reason on the
// Record, at the minor the contract's table gives the event, and the signed body and the column agree. At bind the void is GRANT_VOIDED with refusal_reason and capability_id; at E7 the event is
// REVALIDATION_FAILED with reason and capability_id.
func TestTheVoidOfATierRefusalAtBindWritesItsReasonAndCapabilityAtMinor414(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Void(ctx(t), g, controller.VoidBindingMismatch, &controller.Refusal{Reason: "CONNECTOR_TIER_INSUFFICIENT", CapabilityID: capab}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND schema_version = '4.14' AND body->>'schema_version' = '4.14' AND payload->>'refusal_reason' = 'CONNECTOR_TIER_INSUFFICIENT'`: 1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND payload->>'capability_id' = '` + capab + `'`:                                                                                 1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND payload->>'reason' = 'BINDING_MISMATCH' AND payload->>'to_status' = 'VOID' AND body->>'reason' = 'BINDING_MISMATCH'`:         1,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
}

func TestAVoidThatIsNotARefusalCarriesNoRefusalReasonButIsAtMinor414(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Void(ctx(t), g, controller.VoidPolicySuperseded, nil); err != nil {
		t.Fatal(err)
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND schema_version = '4.14' AND NOT (payload::jsonb ? 'refusal_reason') AND NOT (payload::jsonb ? 'capability_id')`); got != 1 {
		t.Fatalf("the plain void: %d events, want 1", got)
	}
}

func TestRevalidationFailedWritesItsReasonAndCapabilityAtMinor45AndNoFreeText(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "CONNECTOR_TIER_INSUFFICIENT", CapabilityID: capab, PolicyVersion: g.PolicyVersion}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND schema_version = '4.5' AND body->>'schema_version' = '4.5' AND payload->>'reason' = 'CONNECTOR_TIER_INSUFFICIENT' AND payload->>'capability_id' = '` + capab + `' AND payload->>'policy_version' = '` + g.PolicyVersion + `'`: 1,
		`SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload::jsonb ? 'detail'`: 0,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
}

// A1193(a): every 4.5 writer sets capability_id on the two events that carry one. The refusal paths are the writers (the controller names the step's capability on both); a REVALIDATION_FAILED the
// Execution writer is asked to write without one is a writer's defect, so the writer refuses it and nothing is recorded.
func TestTheLedgerRefusesARevalidationFailureWithNoCapabilityOrNoReason(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	for name, e := range map[string]controller.Event{
		"no capability": {Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE"},
		"no reason":     {Type: "REVALIDATION_FAILED", GrantID: g.GrantID, CapabilityID: capab},
	} {
		if err := w.led.Append(ctx(t), tenant, e); err == nil {
			t.Errorf("%s: the writer wrote the event", name)
		}
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED'`); got != 0 {
		t.Fatalf("%d REVALIDATION_FAILED events, want 0", got)
	}
}

// A1193(c), A1202: the changed fact is written as a name and never as a value. A name the contract's pattern does not admit is not written as the member (the refusal itself still is).
func TestARevalidationFailureWritesTheChangedFactKindNameAndNeverAValue(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE", CapabilityID: capab, ChangedFact: "case_version"}); err != nil {
		t.Fatal(err)
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND schema_version = '4.5' AND payload->>'changed_fact' = 'case_version' AND payload->>'reason' = 'EVIDENCE_STALE'`); got != 1 {
		t.Fatalf("the named fact: %d events, want 1", got)
	}
	verifyChain(t, w)
}

func TestAChangedFactThatIsAValueIsNotWrittenAsTheMember(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z][a-z_.]{0,63}$`) // A1207 (3): no digit at all
	for _, value := range []string{"1234", "250000.00", "USD 5000", "0123456789", "****1234", "Case_Version", "case version", "acct_4521", "case_version_2", "a1", "balance is 5000", "", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		w := newWorld(t)
		g := w.issue(t, 1)
		if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE", CapabilityID: capab, ChangedFact: value}); err != nil {
			t.Fatalf("%q: the refusal must still be recorded: %v", value, err)
		}
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload::jsonb ? 'changed_fact'`); got != 0 {
			t.Errorf("%q: written as the member, %d events", value, got)
		}
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload->>'reason' = 'EVIDENCE_STALE'`); got != 1 {
			t.Errorf("%q: the refusal itself: %d events, want 1", value, got)
		}
	}
	if pattern.MatchString("1234") || pattern.MatchString("USD 5000") || pattern.MatchString("acct_4521") {
		t.Fatal("the pattern of A1202 admits a value")
	}
}

// G2 (design v4.3 §19, guarantees.json): no change is sent without a valid, unexpired, unused grant for exactly that change. REQ-EXE-001, REQ-EXE-002, INV-03, INV-17.
// The locks, in the order a second write meets them: the spend's unique constraints (grant_spend), the committed idempotency record, the stored receipt, the Record's own
// GRANT_SPENT event. Every test reads the TARGET's own log (w.target), never only the refusal: a refusal is not proof (design §19 rule 1). SYNTHETIC doubles throughout.

// Rule 1: the second attempt on a spent grant is answered as a replay, and the target's log shows one write and the database one spend.
func TestG2ASecondExecuteOfASpentGrantIsAReplayAndTheTargetsLogShowsOneWrite(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if first := mustExecute(t, w, g.GrantID); first.Receipt == nil || first.Replayed {
		t.Fatalf("the first execute: %+v", first)
	}
	second := mustExecute(t, w, g.GrantID)
	if !second.Replayed || second.Receipt != nil {
		t.Fatalf("the second execute: %+v, want a replay with no new receipt", second)
	}
	if w.target.count() != 1 || w.count(t, `SELECT count(*) FROM grant_spend`) != 1 || w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`) != 1 {
		t.Fatalf("target writes %d, spends %d: want one of each", w.target.count(), w.count(t, `SELECT count(*) FROM grant_spend`))
	}
}

// Rule 3: name each lock, take it off, and see what stops the second write next. The target's log stays at one write through every step.
// The lock that holds when all four below are off is the grant's own status: spend() reads decision_grant.status and returns a replay for any
// status other than ISSUED (spend.go:104-106, `if status != statusIssued`). The Record's GRANT_SPENT event is the evidence of the spend, not the lock.
func TestG2WithEachEarlierLockOffTheNextLockStopsTheSecondWrite(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	mustExecute(t, w, g.GrantID)
	ladder := []struct {
		lock string
		sql  []string
	}{
		{"the spend's unique constraints (single use)", []string{`ALTER TABLE grant_spend DROP CONSTRAINT grant_spend_pkey CASCADE`, `ALTER TABLE grant_spend DROP CONSTRAINT grant_spend_nonce_key`}},
		{"the committed idempotency record", []string{`ALTER TABLE idempotency_record DISABLE TRIGGER USER`, `DELETE FROM idempotency_record`}},
		{"the stored receipt", []string{`ALTER TABLE execution_receipt DISABLE TRIGGER USER`, `DELETE FROM execution_receipt`}},
		{"the spend row itself", []string{`ALTER TABLE grant_spend DISABLE TRIGGER USER`, `DELETE FROM grant_spend`}},
	}
	for _, step := range ladder {
		for _, q := range step.sql {
			if _, err := w.admin.Exec(ctx(t), q); err != nil {
				t.Fatalf("taking off %s: %s: %v", step.lock, q, err)
			}
		}
		out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if err != nil || !out.Replayed || out.Receipt != nil {
			t.Fatalf("with %s off: %+v, %v; want the grant's status (not ISSUED, spend.go:104-106) to stop it as a replay", step.lock, out, err)
		}
		if w.target.count() != 1 {
			t.Fatalf("with %s off the target's log shows %d writes; want 1", step.lock, w.target.count())
		}
	}
	if w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = '`+g.GrantID+`' AND status <> 'ISSUED'`) != 1 {
		t.Fatal("the last lock on this ladder is the grant's status, not ISSUED (spend.go:104-106), and the grant was still ISSUED")
	}
	if w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`) != 1 {
		t.Fatal("the Record's GRANT_SPENT (the evidence of the spend) was not there")
	}
}

// A grant past its window is never spent and never sent; the target's log is empty.
func TestG2AGrantPastItsWindowIsNeverSentAndTheTargetsLogIsEmpty(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.clk.now = w.clk.now.Add(2 * time.Hour) // the test clock is the controller's clock; the grant lived one hour
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil || out.Void != controller.VoidExpired || out.Receipt != nil {
		t.Fatalf("outcome %+v, err %v; want a void grant (EXPIRED)", out, err)
	}
	if w.target.count() != 0 || w.count(t, `SELECT count(*) FROM grant_spend`) != 0 {
		t.Fatalf("target writes %d, spends %d: an expired grant was spent or sent", w.target.count(), w.count(t, `SELECT count(*) FROM grant_spend`))
	}
}

// "For exactly that change": a grant whose parameters are not the plan's is never sent.
func TestG2AGrantForAnotherChangeIsNeverSent(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1, func(g *controller.Grant) {
		g.ParamsHash = "sha256:" + "f" + "0000000000000000000000000000000000000000000000000000000000000000"[1:]
	})
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
		t.Fatalf("outcome %+v, err %v: want BINDING_MISMATCH and no receipt", out, err)
	}
	if w.target.count() != 0 {
		t.Fatalf("the target's log shows %d writes for a grant that names other parameters", w.target.count())
	}
}

// ING-17 red tests (design v4.3 §11.1, §11.2, §22.5 items 1 and 2; rulings A2079, A2080). Each proves a gap in main's code with a failing test; nothing here fixes it.
// All data is SYNTHETIC (AGENT-25): the tenant, the grant, the clock and the target are the rig's own synthetic values (world_test.go).

// advance moves the synthetic clock forward by d at once: the process "freezes" for d (a machine pause) and wakes with the clock past it. SYNTHETIC (AGENT-25).
func (c *tickClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// pastExpiry is how far the frozen process sleeps: the rig's grants expire one hour after issue (world.issueSigned), so two hours is past any expiry the rig sets. It is
// no setting of the product (A2101): it is only "longer than the grant's own lifetime".
const pastExpiry = 2 * time.Hour

// ING-17 (b), A2079, design v4.3 §11.1 step 1, §22.5 item 2, INV-03: the commitment (E8, the spend) checks that the grant is unexpired, in its own transaction. A grant that
// was valid when the Controller read it at E2 and has expired by the time the spend transaction runs is refused: nothing is spent, no idempotency record is written, no Record
// event says it was spent or dispatched, and the grant stays ISSUED (for the Controller to void as EXPIRED).
func TestTheCommitmentRefusesAGrantThatExpiredAfterE2(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1) // expires one hour after issue, by the synthetic clock
	w.clk.advance(pastExpiry)
	if exp, err := time.Parse(time.RFC3339, g.ExpiresAt); err != nil || w.clk.Now().Before(exp) {
		t.Fatalf("rig: the clock %v is not past the grant's expiry %q (%v)", w.clk.Now(), g.ExpiresAt, err)
	}
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-expired-1", LogicalAction: "ESCALATE_CASE"})
	if err == nil && res.Spent {
		t.Fatalf("the commitment spent a grant that expired at %s, at %v: %+v (A2079: the spend transaction must check expiry again)", g.ExpiresAt, w.clk.Now(), res)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM idempotency_record WHERE idempotency_key = 'idem-expired-1'`); n != 0 {
		t.Fatalf("idempotency records for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE object_ref = $1 AND event_type IN ('GRANT_SPENT', 'DISPATCH_ATTEMPTED')`, g.GrantID); n != 0 {
		t.Fatalf("GRANT_SPENT/DISPATCH_ATTEMPTED events for the expired grant = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'ISSUED'`, g.GrantID); n != 1 {
		t.Fatal("the refused commitment changed the grant's status")
	}
}

// ING-17 (b), A2079, design v4.3 §11.1, INV-03, EC-E03: the same gap through the Controller. E2 passes; the clock then moves past the grant's expiry during the slow steps
// before the commitment (here, at the last boundary before E8's transaction); the commitment must refuse it, so nothing is spent and nothing reaches the target.
func TestAGrantThatExpiresBetweenE2AndTheCommitmentIsNeverSpentOrSent(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointInSpendBeforeCommit {
			w.clk.advance(pastExpiry) // the outside reads and the revalidation were slow; the grant expired before the spend's transaction begins
		}
		return nil
	}
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	w.ctl.Boundary = nil
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if n := w.target.count(); n != 0 {
		t.Fatalf("the target received %d write(s) for a grant that expired before its commitment, want 0 (outcome %+v)", n, out)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows for the expired grant = %d, want 0", n)
	}
	if out.Void != controller.VoidExpired {
		t.Fatalf("outcome %+v, want the grant voided as %s", out, controller.VoidExpired)
	}
}

// caseTarget is a SYNTHETIC target: it counts every write request that reaches it on the wire (its own log, never the connector's report) and answers 503, so the attempt is
// OUTCOME_UNKNOWN and nothing else is assumed.
func caseTarget(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var writes atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writes.Add(1)
		}
		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusServiceUnavailable)
		_, _ = rw.Write([]byte(`{"error":{"code":"SYNTHETIC_UNAVAILABLE","retryable":false,"details":[]}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &writes
}

// ING-17 (a), A2080, design v4.3 §11.2, §22.5 item 1, INV-03, AGENT-08: the late send. The commitment is made while the grant is valid; the process then freezes past the
// grant's expiry (the only deadline a commitment carries today) before E9 sends. A commitment's send-by time must be the network call's own deadline, so a process that
// wakes late fails before it sends: the target receives no request. The dispatcher is a plain one that POSTs to the target on the call's own context (wireDispatcher), so the
// test reads what reaches the wire, not what the Controller decided to call.
func TestACommitmentThatWakesAfterItsDeadlineSendsNothing(t *testing.T) {
	w := newWorld(t)
	srv, writes := caseTarget(t)
	w.ctl.Out = wireDispatcher{url: srv.URL}
	g := w.issue(t, 1)
	exp, err := time.Parse(time.RFC3339, g.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var committedAt time.Time
	w.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			committedAt = w.clk.Now()
			w.clk.advance(pastExpiry) // the process froze after the commitment and wakes past the grant's expiry
		}
		return nil
	}
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	w.ctl.Boundary = nil
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if committedAt.IsZero() || !committedAt.Before(exp) {
		t.Fatalf("rig: the commitment was not made before the grant's expiry (committed %v, expiry %v, outcome %+v)", committedAt, exp, out)
	}
	if n := writes.Load(); n != 0 {
		t.Fatalf("the target received %d write request(s) after the commitment's deadline %v (the clock read %v after the run), want 0 (outcome %+v)", n, exp, w.clk.Now(), out)
	}
}

// ING-17, A2080, design v4.3 §11.2, §22.5, INV-07, AGENT-08: no automatic second attempt without a fence. The target answers 503, which is OUTCOME_UNKNOWN; the connector here
// declares no fence (a version check, a repeat key per effect, or expiry at the target), so nothing may send the write again by itself: not the Controller, not the sweeper, not
// a second Execute of the same grant, however long the clock runs on. The count is the target's own. A person decides, under a new grant (the keep-the-key test above).
func TestAnUnknownOutcomeIsNeverFollowedByAnAutomaticSecondWriteWithoutAFence(t *testing.T) {
	w := newWorld(t)
	srv, writes := caseTarget(t)
	w.ctl.Out = wireDispatcher{url: srv.URL}
	g := w.issue(t, 1)
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if n := writes.Load(); n != 1 {
		t.Fatalf("the first attempt reached the target %d times, want 1 (outcome %+v)", n, out)
	}
	for _, step := range []time.Duration{time.Minute, time.Hour, pastExpiry} {
		w.clk.advance(step)
		if _, err := w.ctl.Recover(ctx(t), tenant); err != nil {
			t.Fatalf("recover: %v", err)
		}
		// a spent grant is answered as a replay, or, once its expiry has passed, as an expired void; either way it is not sent (the count below is the proof)
		if again := mustExecute(t, w, g.GrantID); !again.Replayed && again.Void != "EXPIRED" {
			t.Fatalf("a spent grant was answered neither as a replay nor as expired: %+v", again)
		}
	}
	if n := writes.Load(); n != 1 {
		t.Fatalf("after the clock ran on and the sweeper and a second Execute ran, the target received %d writes, want 1: an unknown outcome was sent again with no fence", n)
	}
	if got := w.count(t, `SELECT count(*) FROM execution_receipt`); got != 1 {
		t.Fatalf("receipts = %d, want 1 (one attempt, one receipt)", got)
	}
	verifyChain(t, w)
}

// set puts the synthetic clock at t, so that its next read returns t plus one tick. SYNTHETIC (AGENT-25).
func (c *tickClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// ING-17 (b), A2079, INV-03: the window is not_before <= now < expires_at, the same as E2, so at the expiry instant itself the commitment refuses. The clock's next read is exactly
// the grant's expires_at.
func TestTheCommitmentRefusesAGrantAtItsExpiryInstant(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	exp, err := time.Parse(time.RFC3339, g.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	w.clk.set(exp.Add(-time.Millisecond))
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-expiry-instant-1", LogicalAction: "ESCALATE_CASE"})
	if err == nil && res.Spent {
		t.Fatalf("the commitment spent a grant at its expiry instant %s: %+v", g.ExpiresAt, res)
	}
	if !res.Expired {
		t.Fatalf("the refusal at the expiry instant is %+v (err %v), want Expired", res, err)
	}
}

// ING-17 (b), A2079: one tick before the expiry instant the grant is still in its window and is spent; the check refuses only what has expired.
func TestTheCommitmentSpendsAGrantOneTickBeforeItsExpiry(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	exp, err := time.Parse(time.RFC3339, g.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	w.clk.set(exp.Add(-2 * time.Millisecond))
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-expiry-before-1", LogicalAction: "ESCALATE_CASE"})
	if err != nil || !res.Spent {
		t.Fatalf("one tick before expiry: %+v, %v; want spent", res, err)
	}
}

// spentNothing holds that a commitment refused at its window check wrote nothing: no spend, no idempotency record, no spend or dispatch event, and the grant still ISSUED.
func spentNothing(t *testing.T, w *world, g controller.Grant, key string) {
	t.Helper()
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("grant_spend rows = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM idempotency_record WHERE idempotency_key = $1`, key); n != 0 {
		t.Fatalf("idempotency records = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE object_ref = $1 AND event_type IN ('GRANT_SPENT', 'DISPATCH_ATTEMPTED')`, g.GrantID); n != 0 {
		t.Fatalf("GRANT_SPENT/DISPATCH_ATTEMPTED events = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'ISSUED'`, g.GrantID); n != 1 {
		t.Fatal("the refused commitment changed the grant's status")
	}
}

// SR condition 2 on noema#1857 (ING-17 (b), A2079, INV-03): an expires_at that does not parse is no window, so the commitment spends nothing. A check that reads a parse
// failure as "no expiry" would spend it.
func TestTheCommitmentRefusesAGrantWhoseExpiryDoesNotParse(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	g.ExpiresAt = "SYNTHETIC-not-a-time"
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-expired-2", LogicalAction: "ESCALATE_CASE"})
	if err != nil || res.Spent || !res.Expired {
		t.Fatalf("the commitment of a grant whose expiry does not parse: %+v, %v; want Expired and nothing spent", res, err)
	}
	spentNothing(t, w, g, "idem-expired-2")
}

// SR condition 3 on noema#1857 (ING-17 (b), A2079; decision-grant.v1 not_before and expires_at; INV-03): the commitment checks the grant's whole window, as E2 does,
// not_before <= now < expires_at. A grant that is not valid yet when the spend transaction runs (a clock that moved back since E2) is refused, and nothing is spent.
func TestTheCommitmentRefusesAGrantThatIsNotValidYet(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	g.NotBefore = w.clk.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	res, err := w.led.Spend(ctx(t), controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-expired-3", LogicalAction: "ESCALATE_CASE"})
	if err != nil || res.Spent || !res.Expired {
		t.Fatalf("the commitment of a grant not valid until %s, at %v: %+v, %v; want refused as outside its window and nothing spent", g.NotBefore, w.clk.Now(), res, err)
	}
	spentNothing(t, w, g, "idem-expired-3")
}

// wireDispatcher sends one POST to a target on the call's own context and reports what the transport saw. It adds nothing: the count of writes is the target's own (A2282, INV-07). SYNTHETIC.
type wireDispatcher struct{ url string }

func (d wireDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, nil)
	if err != nil {
		return controller.TransportResult{Class: controller.TransportDefect, RawCode: "REQUEST_NOT_BUILT"}
	}
	r.Header.Set("Idempotency-Key", req.IdempotencyKey)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return controller.TransportResult{Class: controller.TransportTimeout, RawCode: "NO_RESPONSE"}
	}
	_ = resp.Body.Close()
	return controller.TransportResult{Class: controller.TransportServer5xx, RawCode: "SYNTHETIC_UNAVAILABLE"}
}
