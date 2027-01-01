package ledger_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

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
			t.Fatalf("with %s off: %+v, %v; want the Record's GRANT_SPENT to stop it as a replay", step.lock, out, err)
		}
		if w.target.count() != 1 {
			t.Fatalf("with %s off the target's log shows %d writes; want 1", step.lock, w.target.count())
		}
	}
	if w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`) != 1 {
		t.Fatal("the Record's GRANT_SPENT is the last lock on this ladder and it was not there")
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
