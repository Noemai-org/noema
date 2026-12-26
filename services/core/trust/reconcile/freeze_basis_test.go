package reconcile

import (
	"errors"
	"testing"
)

// RES-02, RES-04 (REQ-RES-002; A793, A794): exactly two classifications freeze a target and have a basis; a result still inside its convergence window has none, and a basis of any other
// classification builds no row. All data is SYNTHETIC.
func TestOnlyAContradictionAndAConfirmedCompensationHaveAFreezeBasis(t *testing.T) {
	for _, c := range []Classification{SuccessConfirmed, RejectedConfirmed, OriginAppliedCounterpartUnconfirmed, FinalityPending, CompensationPending, CompensationConfirmed, PossibleDuplicate, Partial,
		ExecutionOutcomeUnknown, ContradictoryState, EventOrderUncertain, InsufficientEvidence, ""} {
		res := Result{Classification: c, RuleID: "R1@1", Contributing: []string{"ev_1"}}
		freezes := c == ContradictoryState || c == CompensationConfirmed
		if c.Freezes() != freezes || (NewFreezeBasis("syn.rules@1", res) != nil) != freezes {
			t.Errorf("%s: freezes %v, basis %v", c, c.Freezes(), NewFreezeBasis("syn.rules@1", res))
		}
		set, err := (&FreezeBasis{RulesetID: "syn.rules@1", Result: res}).Freeze("ten_aa", "corr_synth0001", "syn.item:T1")
		if freezes != (err == nil) || (!freezes && (!errors.Is(err, ErrNotContradictory) || set.Target != "")) {
			t.Errorf("%s: %+v %v", c, set, err)
		}
	}
	res := Result{Classification: ContradictoryState, RuleID: "R1@1", Wait: &Wait{}}
	if NewFreezeBasis("syn.rules@1", res) != nil {
		t.Error("a result that waits for its window has a freeze basis")
	}
}

func TestAFreezeWithNoBasisTenantCorrelationOrTargetIsRefused(t *testing.T) {
	b := &FreezeBasis{RulesetID: "syn.rules@1", Result: Result{Classification: ContradictoryState, RuleID: "R1@1"}}
	for name, f := range map[string]func() (FreezeSet, error){
		"no basis": func() (FreezeSet, error) {
			return (*FreezeBasis)(nil).Freeze("ten_aa", "corr_synth0001", "syn.item:T1")
		},
		"no tenant":      func() (FreezeSet, error) { return b.Freeze("", "corr_synth0001", "syn.item:T1") },
		"no correlation": func() (FreezeSet, error) { return b.Freeze("ten_aa", "", "syn.item:T1") },
		"no target":      func() (FreezeSet, error) { return b.Freeze("ten_aa", "corr_synth0001", "") },
	} {
		if set, err := f(); err == nil || set.Target != "" {
			t.Errorf("%s: %+v %v, want an error and no row", name, set, err)
		}
	}
}
