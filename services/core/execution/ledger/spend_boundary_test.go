package ledger_test

// TST-05 (REQ-TST-008, INV-03, INV-07, AGENT-08; SR2 on noema#1919, finding 3): a boundary INSIDE the spend transaction, after every write of the spend (the grant marked SPENT,
// grant_spend, the idempotency record, GRANT_SPENT and DISPATCH_ATTEMPTED) and before the commit. The controller's PointInSpendBeforeCommit fires before Ledger.Spend is called, so a
// kill there proves nothing about an open spend transaction. A hook is nil in production. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/ledger"
)

// A hook that fails inside the spend transaction rolls the whole transaction back: the grant is still ISSUED and nothing is spent, recorded or dispatched. The hook runs while the
// transaction holds its writes (a NOWAIT lock on the grant row fails), so the boundary is after the writes and not merely somewhere in the function.
func TestAKillInsideTheSpendTransactionLeavesTheGrantUnspentAndNothingDispatched(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	locked, reached := false, false
	w.led.Boundary = func(p ledger.Point) error {
		if p == ledger.PointInSpendTxBeforeCommit {
			reached = true
			locked = lockedAtTheHook(t, w, `SELECT 1 FROM decision_grant WHERE grant_id = $1`, g.GrantID)
			return ledger.ErrCrash
		}
		return nil
	}
	if _, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err == nil {
		t.Fatal("Execute succeeded; want the injected crash to stop it inside the spend transaction")
	}
	if !reached {
		t.Fatal("the spend boundary was never reached")
	}
	if !locked {
		t.Fatal("at the hook the grant row was not yet updated by the spend transaction: the boundary is not after the writes")
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g.GrantID); n != 0 {
		t.Fatalf("%d grant_spend rows after the kill, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'ISSUED'`, g.GrantID); n != 1 {
		t.Fatalf("the grant is not still ISSUED after the kill (%d rows with that status)", n)
	}
	wantRows(t, receiptRows(t, w, g.GrantID), map[string]int{"GRANT_SPENT events": 0, "DISPATCH_ATTEMPTED events": 0, "execution_receipt": 0}, "after the kill")
	if w.target.count() != 0 {
		t.Fatalf("%d dispatches, want 0: nothing is sent when the spend did not commit", w.target.count())
	}
	w.led.Boundary = nil // the process is back: the same grant is spent once and dispatches once
	if _, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err != nil {
		t.Fatalf("executing the same grant after the crash: %v", err)
	}
	if w.target.count() != 1 {
		t.Fatalf("%d dispatches after the retry of the same grant, want 1", w.target.count())
	}
	verifyChain(t, w)
}
