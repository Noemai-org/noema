package intake

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// SYNTHETIC fixtures only (AGENT-25). A1264: a plan that is not valid says why, in a fixed vocabulary, and stays UNKNOWN PLAN_INVALID. Proves REQ-TRU-002, INV-16.
func TestT14APlanThatIsNotValidNamesWhy(t *testing.T) {
	for _, c := range []struct {
		name    string
		plan    Plan
		planErr error
		want    string
	}{
		{"the planner says invalid", Plan{}, ErrPlanInvalid, "plan_planner_invalid_first_not_read_no_runnable_port"},
		{"a write with no step", Plan{Hash: tPlanHash}, nil, "plan_not_well_formed"},
		{"a step with another target", Plan{}, nil, "plan_target_differs"},
	} {
		f := newFake13()
		f.plan, f.planErr = c.plan, c.planErr
		if c.want == "plan_target_differs" {
			// the step names the capability the fake runs (the one that passes the capability check), so only its target differs from the intent's
			f.plan = Plan{Hash: tPlanHash, Steps: []PlanStep{{CapabilityID: newFake13().plan.Steps[0].CapabilityID, TargetRef: "txn_synth0099", ParamsHash: tHash}}}
		}
		ev := newEval13(t, f)
		ev.late.needsWrite = true
		res := run13(t, ev)
		wantUnknown(t, c.name, res, "PLAN_INVALID", decide.T14Plan, decide.StepTerminal)
		if res.FailedBecause != c.want {
			t.Errorf("%s: failed because %q, want %q", c.name, res.FailedBecause, c.want)
		}
	}
}
