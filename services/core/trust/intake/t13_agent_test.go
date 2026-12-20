package intake

// BEN-39 P6b (A1490: "SELF is ineligible for an agent"; P8's confirm.CheckRequirementFor; REQ-TRU-009, INV-25; SYNTHETIC): T13 makes no confirmation request
// under SELF for an intent an agent proposed: the requester's own answer would be the agent's. The evaluation fails closed (UNKNOWN) and nothing is recorded.
// A person's intent and an agent's intent under another requirement are unchanged.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestT13MakesNoSelfRequestForAnAgentsIntent(t *testing.T) {
	f := pendingNew(newFake13())
	ev := confirmEval(t, f)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	res := run13(t, ev)
	wantUnknown(t, "an agent under SELF", res, "INTERNAL_ERROR", decide.T13Confirmation, decide.StepFailed)
	wantRecordedNothing(t, "an agent under SELF", f)
}

func TestT13AnAgentsIntentUnderAnotherRequirementIsUnchanged(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:supervisor"} {
		f := pendingNew(newFake13())
		f.conf.NewRequest.Requirement = requirement
		ev := confirmEval(t, f)
		ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
		res := run13(t, ev)
		if res.Decision.Outcome() != decide.Confirm {
			t.Fatalf("%s: outcome %s %v, want CONFIRM", requirement, res.Decision.Outcome(), codes13(res.Decision))
		}
		if r := rec0(t, f); r.ConfirmationRequest == nil || r.ConfirmationRequest.Requirement != requirement {
			t.Fatalf("%s: the request %+v", requirement, r.ConfirmationRequest)
		}
	}
	f := pendingNew(newFake13()) // a person's intent under SELF: as before
	if res := run13(t, confirmEval(t, f)); res.Decision.Outcome() != decide.Confirm {
		t.Fatalf("a person's SELF request: %s", res.Decision.Outcome())
	}
}
