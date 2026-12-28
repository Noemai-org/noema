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
	if len(f.recReqs) != 1 || f.recReqs[0].HandoffCapabilityID != capRoute {
		t.Fatalf("the record requests %+v, want one that names %s", f.recReqs, capRoute)
	}
}

// An ESCALATE reached while deciding a later step is a handoff about the step's own capability, whatever the intent asked for.
func TestTheRecordOfAnEscalateOnALaterStepNamesTheStepsCapability(t *testing.T) {
	f, p, r := stepFake()
	f.rec = RecordResult{DecisionID: "dec_synth0007"}
	ev := stepEval13(t, f, p, r, capRoute)
	ev.intent.RequestedCapability = "some.other.capability"
	runEscalate(t, ev, ev.policySteps())
	if len(f.recReqs) != 1 || f.recReqs[0].HandoffCapabilityID != capRoute {
		t.Errorf("the record requests %+v, want one that names the step's capability", f.recReqs)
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
