package controller_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326; SR2 and the coordinator on noema#1917): INV-17, single use, as a clean assertion. A grant is spent once: presented again, the answer is "replayed", nothing
// more is spent and nothing more is dispatched, whatever the network did the first time. A failure names INV-17 and single use; it is never a crash of the simulated world. SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"
)

func TestINV17SingleUseASecondPresentationOfASpentGrantIsRefusedAndNeverDispatchedAgain(t *testing.T) {
	check := func(ft failer, fault FaultMode, times int) {
		w := NewWorld(secret)
		w.SetFaults(func() FaultMode { return fault })
		g := fresh(w, w.Clock.Now())
		w.Store(g)
		for i := 1; i <= times; i++ {
			ctx, cancel := deadline()
			out, _ := controllerFor(w, nil).Execute(ctx, TenantID, g.Grant.GrantID)
			cancel()
			if i > 1 && !out.Replayed {
				ft.Fatalf("INV-17 single use: presentation %d of a spent grant under fault %d was not answered as a replay: %+v", i, fault, out)
			}
		}
		if n := len(w.Snapshot().Dispatches); n != 1 {
			ft.Fatalf("INV-17 single use: a grant presented %d times under fault %d was dispatched %d times, want exactly 1", times, fault, n)
		}
		if n := len(w.Snapshot().Spent); n != 1 {
			ft.Fatalf("INV-17 single use: a grant presented %d times under fault %d was spent %d times, want exactly 1", times, fault, n)
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		check(rt, rapid.SampledFrom(Modes()).Draw(rt, "fault"), rapid.IntRange(2, 5).Draw(rt, "presentations"))
	})
	check(t, FaultNone, 3)
}
