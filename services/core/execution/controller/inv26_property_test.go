package controller_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-26 as a property. For any policy version in force for the grant's own policy, the grant runs exactly when that version is the one it was decided
// under; any other version (newer or older) voids it as superseded and nothing is dispatched. Data is SYNTHETIC.

import (
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestINV26AnyOtherPolicyVersionInForceVoidsTheGrantAndNothingIsDispatched(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		active := fmt.Sprintf("%d.%d", rapid.IntRange(0, 4).Draw(rt, "major"), rapid.IntRange(0, 4).Draw(rt, "minor"))
		w, c, _ := setup(t)
		w.Mutate(func(w *World) { w.ActivePolicies["sim.pol"] = active })
		g := w.IssueGrantWithPolicy(1, w.Clock.Now().Add(-time.Minute), w.Clock.Now().Add(5*time.Minute), "sim.pol@1.0")
		w.Store(g)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil {
			rt.Fatal(err)
		}
		if active == "1.0" {
			if out.Void != "" || len(w.Snapshot().Dispatches) == 0 {
				rt.Fatalf("the version it was decided under is in force, yet void=%q dispatches=%d", out.Void, len(w.Snapshot().Dispatches))
			}
			return
		}
		if out.Void != controller.VoidPolicySuperseded || len(w.Snapshot().Dispatches) != 0 {
			rt.Fatalf("version %s in force: void=%q dispatches=%d, want a void and no dispatch", active, out.Void, len(w.Snapshot().Dispatches))
		}
	})
}
