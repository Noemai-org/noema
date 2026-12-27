package intake

// EXE-18 (REQ-TRU-010; INV-25): what the record request of an ESCALATE says for its handoff. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestTheRecordOfAnEscalateNamesTheCapabilityItIsAbout(t *testing.T) {
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0007"}
	ev := newEval13(t, f)
	ev.intent.RequestedCapability = capRoute
	runEscalate(t, ev, ev.lateSteps())
	if len(f.recReqs) != 1 || f.recReqs[0].HandoffCapabilityID != capRoute || f.recReqs[0].HandoffStepOf != "" || f.recReqs[0].DispositionDecisionID != "" {
		t.Fatalf("the record requests %+v, want one that names %s and no step", f.recReqs, capRoute)
	}
}

// An ESCALATE reached while deciding a step of the escalation plan is not another handoff. A step outside the plan, or a service with no plan, is an ordinary decision: its ESCALATE is a handoff.
func TestAnEscalateOnAStepOfTheEscalationPlanNamesTheHandoffItBelongsTo(t *testing.T) {
	const disposition = "dec_synth0009"
	for name, tc := range map[string]struct {
		set         EscalationSteps
		disposition string
		want        string
	}{
		"a step of the plan":         {escalationSet{capRoute: true}, disposition, disposition},
		"a step outside the plan":    {escalationSet{"some.other.capability": true}, disposition, ""},
		"no plan":                    {nil, disposition, ""},
		"a step with no disposition": {escalationSet{capRoute: true}, "", ""},
	} {
		f, p, r := stepFake()
		f.rec = RecordResult{DecisionID: "dec_synth0007"}
		ev := stepEval13(t, f, p, r, capRoute)
		ev.svc.Escalation, ev.step.disposition = tc.set, tc.disposition
		ev.intent.RequestedCapability = "some.other.capability"
		runEscalate(t, ev, ev.policySteps())
		if len(f.recReqs) != 1 || f.recReqs[0].HandoffStepOf != tc.want || f.recReqs[0].HandoffCapabilityID != capRoute || f.recReqs[0].DispositionDecisionID != "" {
			t.Errorf("%s: the record requests %+v, want one that names %q and the step's capability", name, f.recReqs, tc.want)
		}
	}
}

func runEscalate(t *testing.T, ev *evaluation, steps decide.Steps) {
	t.Helper()
	steps[decide.T12Clocks-1] = func(context.Context) decide.StepResult {
		r, err := ev.resolved()
		if err != nil {
			return decide.FailStep(err)
		}
		return escalateCore(r, "NO_RUNNABLE_CAPABILITY", passed())
	}
	if res := ev.run(tctx(t), steps); res.Decision.Outcome() != decide.Escalate {
		t.Fatalf("%s, want ESCALATE", res.Decision.Outcome())
	}
}
