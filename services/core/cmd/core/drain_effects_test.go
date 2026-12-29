package main

// EXE-19 (REQ-EXE-004, REQ-EXE-006; INV-03, INV-07, AGENT-07, AGENT-08; Codex's review of noema#1899): what the target holds when a drain gives up on a write, before it was sent, while the target works
// on it and after it was made. Ending the call proves nothing about the target, so the Record must say that the attempt was made and nothing about how it ended, and no later presentation may send it
// again. The rig of rcv06_rig_test.go: the composed Execution side, PostgreSQL and the synthetic target's own process. SYNTHETIC throughout.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// gatedController is the rig's Controller called through the worker's one bound (activityBound), as the worker called its executor port before the case system left (A2309). The worker
// has no external write port on main now; the composition of the bound and the Controller is what this test pins, so a later write port that goes through the bound keeps its guarantee.
type gatedController struct {
	r *rcvRig
	b activityBound
}

func (g gatedController) ExecuteGrant(ctx context.Context, tenantID, grantID string) (struct{}, error) {
	return struct{}{}, g.b.call(ctx, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		_, err := g.r.ctl.Execute(ctx, tenantID, grantID)
		return err
	})
}

// slowTarget makes the target wait inside its own transaction until release is called.
func (tg *rcvTarget) slowTarget(t *testing.T) (release func()) {
	t.Helper()
	tx, err := tg.db.Begin(rcvCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(rcvCtx(t), `LOCK TABLE effects IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	return func() { _ = tx.Rollback(rcvCtx(t)) }
}

// awaitLocks waits until the number of locks on the target's effects table that match is not zero (some) or is zero, and says whether it came to that.
func (tg *rcvTarget) awaitLocks(ctx context.Context, match string, some bool) bool {
	for range 400 {
		var n int
		if err := tg.db.QueryRow(ctx, `SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation WHERE c.relname = 'effects' AND `+match).Scan(&n); err != nil {
			return false
		}
		if n > 0 == some {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return false
}

func TestWhatTheTargetHoldsWhenADrainGivesUpOnAWrite(t *testing.T) {
	for _, tc := range []struct {
		name    string
		at      controller.Point
		slow    bool
		minimum int // the fewest and the most effects the target may hold
		maximum int
	}{
		{"before the grant is spent", controller.PointInSpendBeforeCommit, false, 0, 0},
		{"after the spend and before the write is sent", controller.PointAfterSpend, false, 0, 0},
		{"while the target works on it", controller.PointAfterSpend, true, 0, 1}, // the target may finish what it began: only a read of it can say
		{"after the target made it and before the receipt", controller.PointAfterDispatch, false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRCVRig(t)
			grant, _, err := r.rcvIssue(rcvCtx(t), time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			before, clk := r.tg.effects(t), newSpClock()
			gate, err := newActivityGate(spDrain, clk)
			if err != nil {
				t.Fatal(err)
			}
			shut := make(chan error, 1)
			giveUp := func() {
				go func() { shut <- gate.shut() }()
				clk.awaitDrain(t)
				clk.Advance(spDrain)
				<-gate.over.Done()
			}
			release, reached := func() {}, make(chan bool, 1)
			r.ctl.Boundary = func(p controller.Point) error {
				if p != tc.at {
					return nil
				}
				if tc.slow {
					release = r.tg.slowTarget(t)
					ctx := rcvCtx(t)
					go func() { reached <- r.tg.awaitLocks(ctx, `NOT l.granted`, true); giveUp() }()
				} else {
					giveUp()
				}
				return nil
			}
			worker := gatedController{r, activityBound{gate, time.Hour}}
			if _, err := worker.ExecuteGrant(rcvCtx(t), rcvTenant, grant); err == nil {
				t.Error("the ended call reported no error")
			}
			if err := <-shut; err == nil {
				t.Error("the drain did not give up")
			}
			release()
			if tc.slow && (!<-reached || !r.tg.awaitLocks(rcvCtx(t), `true`, false)) {
				t.Fatal("the write never reached the target, or the target never finished with it")
			}
			r.ctl.Boundary = nil

			// The process is going down: the worker takes no further call.
			if _, err := worker.ExecuteGrant(rcvCtx(t), rcvTenant, grant); !errors.Is(err, ErrWorkerStopping) {
				t.Errorf("a call after the drain: %v; want ErrWorkerStopping", err)
			}
			spent := tc.at != controller.PointInSpendBeforeCommit
			if n := r.has("DISPATCH_ATTEMPTED", grant); (n == 1) != spent {
				t.Errorf("%d DISPATCH_ATTEMPTED; spent %v", n, spent)
			}
			if n := r.has("RECEIPT", grant); n != 0 {
				t.Errorf("%d receipts for a write whose end nobody recorded", n)
			}
			if n := r.tg.effects(t) - before; n < tc.minimum || n > tc.maximum {
				t.Errorf("the target holds %d effects; want %d to %d", n, tc.minimum, tc.maximum)
			}
			if !spent {
				return
			}
			// The next process recovers the attempt: its outcome is unknown and is for Outcome to read back. The grant, presented again, sends nothing.
			held := r.tg.effects(t)
			if n, err := r.ctl.Recover(rcvCtx(t), rcvTenant); err != nil || n != 1 {
				t.Errorf("recovered %d, %v; want the one attempt", n, err)
			}
			if n := r.count(`SELECT count(*) FROM execution_receipt WHERE tenant_id = $1 AND grant_id = $2 AND execution_state = 'OUTCOME_UNKNOWN'`, rcvTenant, grant); n != 1 {
				t.Errorf("%d receipts say OUTCOME_UNKNOWN; want one", n)
			}
			if out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, grant); err != nil || out.Receipt != nil || !out.Replayed && out.Void == "" {
				t.Errorf("the grant presented again: %+v, %v; want a replay or a refusal", out, err)
			}
			if n := r.tg.effects(t); n != held || r.has("DISPATCH_ATTEMPTED", grant) != 1 {
				t.Errorf("%d effects after %d, Record %v; want nothing sent again", n, held, r.events())
			}
		})
	}
}
