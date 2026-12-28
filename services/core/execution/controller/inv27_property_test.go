package controller_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-27 as a property. For any version the target holds, the write goes ahead exactly when it is the version the grant bound; any other version aborts
// the write with a void, spends nothing, raises one recovery request back to Trust, and executing again does not dispatch (no automatic retry). Data is SYNTHETIC.

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestINV27AnyVersionOtherThanTheBoundOneAbortsTheWriteAndNothingRetriesIt(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		held := fmt.Sprintf("v_%d", rapid.IntRange(1, 6).Draw(rt, "held version"))
		w, c, g := setup(t)
		w.Mutate(func(w *World) { w.TargetVersion = held })
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil {
			rt.Fatal(err)
		}
		if held == "v_1" {
			if out.Void != "" || len(w.Snapshot().Dispatches) == 0 {
				rt.Fatalf("the bound version is held, yet void=%q dispatches=%d", out.Void, len(w.Snapshot().Dispatches))
			}
			return
		}
		s := w.Snapshot()
		if out.Void != controller.VoidStateChanged || len(s.Dispatches) != 0 || len(s.Effects) != 0 || len(s.Spent) != 0 || len(w.Recovery) != 1 {
			rt.Fatalf("version %s held: void=%q dispatches=%d spent=%d recovery=%d", held, out.Void, len(s.Dispatches), len(s.Spent), len(w.Recovery))
		}
		if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || len(w.Snapshot().Dispatches) != 0 {
			rt.Fatalf("executing again dispatched, or failed: %v", err)
		}
	})
}
