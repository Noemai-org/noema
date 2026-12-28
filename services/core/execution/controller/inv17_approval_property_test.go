package controller_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326; SR2 on noema#1917): INV-17 and INV-34, the approval clause. A write through a connector qualified at tier B dispatches only when the grant
// carries the recorded approval Trust spent (confirmation_event_id); without it the answer is a CONFIRM and nothing is spent or written, whatever the network does and however often the
// grant is presented. With the approval it is dispatched once. SYNTHETIC.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/connector"
)

func TestINV17ATierBWriteDispatchesOnlyWithTheRecordedApprovalAndOnlyOnce(t *testing.T) {
	check := func(ft failer, approved bool, fault FaultMode, times int) {
		w, c := governedWorld(t)
		w.SetFaults(func() FaultMode { return fault })
		w.Qual = qual(connector.TierB, w, time.Hour)
		w.MinTier = "B"
		g := autonomousGrant(w)
		if approved {
			g = approvedGrant(w)
		}
		for i := 0; i < times; i++ {
			_, _ = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		}
		s := w.Snapshot()
		switch {
		case !approved && (len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(w.SpendCmds) != 0):
			ft.Fatalf("a tier B write with no recorded approval under fault %d: %d dispatches, %d spent, %d spend commands; want nothing written", fault, len(s.Dispatches), len(s.Spent), len(w.SpendCmds))
		case approved && len(s.Dispatches) != 1:
			ft.Fatalf("a tier B write with its recorded approval, presented %d times under fault %d, was dispatched %d times; want exactly 1", times, fault, len(s.Dispatches))
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		check(rt, rapid.Bool().Draw(rt, "approved"), rapid.SampledFrom(Modes()).Draw(rt, "fault"), rapid.IntRange(1, 4).Draw(rt, "presentations"))
	})
	for _, approved := range []bool{false, true} { // and with no seed at all
		check(t, approved, FaultNone, 3)
	}
}
