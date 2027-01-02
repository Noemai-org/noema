package intake

// BEN-39 P6b items 9 and 10 (A1490: "SELF is ineligible for an agent"; A1678, A1496: an agent's request never reaches a role confirmation; P8's confirm.CheckRequirementFor;
// REQ-TRU-009, INV-25, EC-E16; SYNTHETIC): T13 makes no confirmation request under SELF or any ROLE requirement (the end user's role among them, which the route test names) for an intent an agent proposed, because the person the agent acts
// for may answer it. The refusal is a recorded decision: REJECT NOT_AUTHORIZED, recorded first, with no request and no grant, so the proposal's status reads a decision and
// never stays RECEIVED. MAKER_CHECKER (the approver channel) for an agent, and a person's intent under any requirement, are unchanged.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestT13AnAgentsIntentUnderSelfOrARoleIsARecordedRefusal(t *testing.T) {
	for _, requirement := range []string{"SELF", "ROLE:approver", "ROLE:supervisor"} {
		f := pendingNew(newFake13())
		f.conf.NewRequest.Requirement = requirement
		f.rec = RecordResult{DecisionID: "dec_synth0002"}
		ev := confirmEval(t, f)
		ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
		res := run13(t, ev)
		if res.Decision.Outcome() != decide.Reject || !reflect.DeepEqual(codes13(res.Decision), []string{"NOT_AUTHORIZED"}) {
			t.Errorf("%s: %s %v; want REJECT [NOT_AUTHORIZED]", requirement, res.Decision.Outcome(), codes13(res.Decision))
			continue
		}
		if f.called("Recorder.Record") != 1 {
			t.Errorf("%s: recorded %d times; want once", requirement, f.called("Recorder.Record"))
			continue
		}
		if r := rec0(t, f); r.ConfirmationRequest != nil || r.Decision.Outcome() != decide.Reject || r.DeclinedRequestID != "" {
			t.Errorf("%s: recorded %+v; want the REJECT with no request", requirement, r)
		}
	}
}

// EC-E16: when the Record cannot take the refusal, nothing else happens and the evaluation ends in UNKNOWN, never in a REJECT the caller could take as recorded.
func TestT13AnAgentsRefusalTheRecordCannotTakeIsUnknown(t *testing.T) {
	f := pendingNew(newFake13())
	f.recErr = errInjected
	ev := confirmEval(t, f)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	if res := run13(t, ev); res.Decision.Outcome() != decide.Unknown {
		t.Fatalf("%s %v; want UNKNOWN", res.Decision.Outcome(), codes13(res.Decision))
	}
}

func TestT13AnAgentsMakerCheckerAndAPersonsRequestsAreUnchanged(t *testing.T) {
	f := pendingNew(newFake13())
	f.conf.NewRequest.Requirement = "MAKER_CHECKER"
	ev := confirmEval(t, f)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	if res := run13(t, ev); res.Decision.Outcome() != decide.Confirm {
		t.Fatalf("an agent's MAKER_CHECKER: %s %v, want CONFIRM", res.Decision.Outcome(), codes13(res.Decision))
	}
	if r := rec0(t, f); r.ConfirmationRequest == nil || r.ConfirmationRequest.Requirement != "MAKER_CHECKER" {
		t.Fatalf("the request %+v", r.ConfirmationRequest)
	}
	for _, requirement := range []string{"SELF", "ROLE:approver", "ROLE:supervisor", "MAKER_CHECKER"} {
		f := pendingNew(newFake13())
		f.conf.NewRequest.Requirement = requirement
		if res := run13(t, confirmEval(t, f)); res.Decision.Outcome() != decide.Confirm {
			t.Fatalf("a person's %s request: %s", requirement, res.Decision.Outcome())
		}
	}
}

// A Recorder answer that is not a recorded REJECT (no decision ID, a grant, a confirmation request) is not taken as recorded: the evaluation ends in UNKNOWN.
func TestT13AnAgentsRefusalWithARecorderAnswerOutsideTheContractIsUnknown(t *testing.T) {
	for name, rec := range map[string]RecordResult{
		"no decision id": {},
		"a grant":        {DecisionID: "dec_synth0002", GrantIDs: []string{"grt_synth0001"}},
		"a request":      {DecisionID: "dec_synth0002", ConfirmationRequestID: "cfr_synth0002"},
	} {
		f := pendingNew(newFake13())
		f.rec = rec
		ev := confirmEval(t, f)
		ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
		if res := run13(t, ev); res.Decision.Outcome() != decide.Unknown {
			t.Errorf("%s: %s %v; want UNKNOWN", name, res.Decision.Outcome(), codes13(res.Decision))
		}
	}
}
