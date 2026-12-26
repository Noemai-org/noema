package intake

import "testing"

// BEN-39 P5b (A1490 D5 and D13, S4, REQ-EXE-008, INV-03, INV-17; SYNTHETIC data): the ALLOW of an intent an agent proposed hands the Recorder the delegation the stored intent names, so that
// every grant of its steps is issued as an agent's. The delegation is the admitted intent's, which the adapter read from the stored, hashed document, never the request's (AGENT-09). A person's
// intent carries none.
func TestAnAgentsAllowCarriesTheStoredDelegationToTheRecorder(t *testing.T) {
	f := newFake13()
	ev := newEval13(t, f)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	run13(t, ev)
	got := rec0(t, f)
	if len(got.Steps) == 0 {
		t.Fatalf("the fixture's ALLOW has no step; calls %v", f.calls)
	}
	if got.Agent == nil || got.Agent.DelegationRef != "dlg_synth01" {
		t.Fatalf("the record request carries agent %+v; want the stored delegation dlg_synth01", got.Agent)
	}
}

func TestAPersonsAllowCarriesNoAgent(t *testing.T) {
	f := newFake13()
	run13(t, newEval13(t, f))
	if got := rec0(t, f); len(got.Steps) == 0 || got.Agent != nil {
		t.Fatalf("steps %d agent %+v; a person's ALLOW names no agent", len(got.Steps), got.Agent)
	}
}
