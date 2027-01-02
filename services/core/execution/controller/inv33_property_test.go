package controller_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-33 as a property over the real controller. One governed write is one atomic command at the target: however often the grant is presented and whatever the
// network does, the target receives one command, made for the one grant, as its first attempt, and never a sequence of steps composed by Noema. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"
)

func TestINV33OneGovernedWriteIsOneCommandAtTheTargetAndNeverASequence(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		fault := rapid.SampledFrom(Modes()).Draw(rt, "fault")
		times := rapid.IntRange(1, 4).Draw(rt, "presentations")
		w := NewWorld(secret)
		w.SetFaults(func() FaultMode { return fault })
		g := fresh(w, w.Clock.Now())
		w.Store(g)
		present(w, g.Grant.GrantID, times)
		sent := w.Snapshot().Dispatches
		if len(sent) != 1 {
			rt.Fatalf("under fault %d, %d presentations sent %d commands, want one", fault, times, len(sent))
		}
		if sent[0].GrantID != g.Grant.GrantID || sent[0].Attempt != 1 {
			rt.Fatalf("the command %+v is not the one the grant %s names", sent[0], g.Grant.GrantID)
		}
	})
}
