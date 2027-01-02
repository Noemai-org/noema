package decide_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-06 as a property. For any set of material flags and any statuses of the required slots, Admit gives a resolved intent exactly when
// there is no flag and every required slot is RESOLVED; every other intent is only an unresolved one, which has no Allow, Confirm or Reject to call. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestINV06AnUnresolvedMaterialAmbiguityLeavesNoOutcomeButClarifyOrEscalate(t *testing.T) {
	status := rapid.SampledFrom([]decide.SlotStatus{decide.SlotResolved, decide.SlotResolved, decide.SlotResolved, decide.SlotUnresolved, decide.SlotAmbiguous, decide.SlotAbsent})
	rapid.Check(t, func(rt *rapid.T) {
		v := decide.IntentView{Version: rapid.IntRange(1, 9).Draw(rt, "version"), RequiredSlots: map[string]decide.SlotStatus{}}
		for i, n := 0, rapid.IntRange(0, 5).Draw(rt, "slots"); i < n; i++ {
			v.RequiredSlots[string(rune('a'+i))] = status.Draw(rt, "slot status")
		}
		if rapid.Bool().Draw(rt, "a material flag") {
			v.MaterialFlags = []string{"AMOUNT_AMBIGUOUS"}
		}
		want := len(v.MaterialFlags) == 0
		for _, s := range v.RequiredSlots {
			want = want && s == decide.SlotResolved
		}
		a := decide.Admit(v)
		_, isResolved := a.Resolved()
		_, isUnresolved := a.Unresolved()
		if isResolved == isUnresolved {
			rt.Fatalf("%+v: resolved=%v unresolved=%v, want exactly one", v, isResolved, isUnresolved)
		}
		if isResolved != want {
			rt.Fatalf("%+v: resolved=%v, want %v", v, isResolved, want)
		}
	})
}
