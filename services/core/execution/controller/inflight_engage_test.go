package controller_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): work already in flight when a brake is engaged is not cancelled mid-air (the brake stops future work, not a committed
// external change, cmd/ops/SCOPED_BRAKE.md). It is fenced: it completes with its receipt on the Record, and it is never dispatched a second time, by a replay or by a new presentation of the
// grant. The simulated switch stands for any engage: Execution reads the switch and the scopes in the same transaction of the spend, and nothing is read between the spend and the dispatch.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestAnEngageAfterTheSpendLetsTheInFlightWriteFinishAndNeverDispatchesItAgain(t *testing.T) {
	for _, at := range []controller.Point{controller.PointAfterSpend, controller.PointAfterDispatch} {
		w, c, g := setup(t)
		c.Boundary = func(p controller.Point) error {
			if p == at {
				w.Mutate(func(w *World) { w.KillSwitch = true })
			}
			return nil
		}
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Void != "" || out.Receipt == nil {
			t.Fatalf("engage at %v: outcome %+v, err %v; want the in-flight write to finish with a receipt", at, out, err)
		}
		if n := len(w.Snapshot().Dispatches); n != 1 {
			t.Fatalf("engage at %v: %d dispatches, want 1", at, n)
		}
		c.Boundary = nil
		// with the switch still on, a second presentation is a refusal that changes nothing (the real spend store's void of a spent grant is a no-op); once it is cleared it is a replay
		again, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || again.Receipt != nil || len(w.Snapshot().Dispatches) != 1 {
			t.Fatalf("engage at %v: a second presentation gave %+v, err %v, %d dispatches; want nothing sent", at, again, err, len(w.Snapshot().Dispatches))
		}
		w.Mutate(func(w *World) { w.KillSwitch = false })
		again, err = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || !again.Replayed || again.Receipt != nil {
			t.Fatalf("engage at %v, cleared: a second presentation gave %+v, err %v; want a replay that sends nothing", at, again, err)
		}
		if n := len(w.Snapshot().Dispatches); n != 1 {
			t.Fatalf("engage at %v: %d dispatches after the replays, want 1 (never re-dispatched)", at, n)
		}
	}
}

func TestAnEngageBeforeTheSpendStopsTheWriteBeforeItIsDispatched(t *testing.T) {
	for _, at := range []controller.Point{controller.PointAfterE6, controller.PointAfterE7, controller.PointInSpendBeforeCommit} {
		w, c, g := setup(t)
		c.Boundary = func(p controller.Point) error {
			if p == at {
				w.Mutate(func(w *World) { w.KillSwitch = true })
			}
			return nil
		}
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		// engaged at the last boundary before the spend commits: the spend itself reads the switch in its own transaction (spend.go), so the grant is voided and nothing leaves
		if err != nil || out.Void != controller.VoidWritesDisabled || len(w.Snapshot().Dispatches) != 0 {
			t.Fatalf("engage at %v: outcome %+v, err %v, dispatches %d; want a void with WritesDisabled and no dispatch", at, out, err, len(w.Snapshot().Dispatches))
		}
	}
}
