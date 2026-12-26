package intake

// BEN-39 release 2 (the prompt of 24 Dec 2026: "A handoff never counts against a rate"; REQ-TRU-012, REQ-TRU-010; A1257, A1726): the step of the escalation plan that an
// ESCALATE hands off to (a verified continuation) is never refused RATE_LIMITED and never asks the Rates port, even for an agent's intent whose principal is over the rate
// of that capability. The agent's own writes stay limited. Every value is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// a2054HandoffStepEv is an agent's verified escalation step on tCreateCap, with the Rates port saying the principal is over the rate of every capability.
func a2054HandoffStepEv(t *testing.T) (*evaluation, *rateFake) {
	t.Helper()
	p := newA1257Ports()
	p.pol = decided(policy.Permit, "")
	ev := a1257Ev(t, p, goodDisposition(), tCreateCap)
	ev.step.runnable = runnableOf{tCreateCap}
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	rf := &rateFake{over: map[string]bool{tCreateCap: true, tWriteCap: true}}
	ev.svc.Rates = rf
	return ev, rf
}

func TestAHandoffStepOfAnAgentsIntentIsNeverRateLimited(t *testing.T) {
	ev, rf := a2054HandoffStepEv(t)
	run(t, ev, decide.T3WritesEnabled) // T3 makes a verified step the write of its evaluation (A1257)
	if !ev.late.needsWrite {
		t.Fatal("the verified step is not a write after T3: the test would prove nothing")
	}
	d, trace := run(t, ev, decide.T11Policy)
	if d.Outcome() == decide.Reject {
		t.Fatalf("a handoff step was refused: %s %v; want it to go on past T11", d.Outcome(), trace)
	}
	wentOn(t, "a handoff step at T11", trace, decide.T11Policy)
	if len(rf.asked) != 0 {
		t.Fatalf("the Rates port was asked %+v for a handoff step; a handoff never counts against a rate", rf.asked)
	}
}

func TestAnAgentsOwnWriteOverTheRateIsStillRejected(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, _ := writeEv(t, []string{tCreateCap}, rf)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "an agent's own write over the rate", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"},
		rejectLayers)
}

// A step the Record does not verify is not a handoff, and it never passes T11, even when its own intent leads to a write: it is outside the set T11 decides and fails
// closed before the rate is asked. (The rate rule's own check of the disposition is then defence in depth: a mutant that skips it for an unverified step is equivalent.)
func TestAStepTheRecordDoesNotVerifyNeverPassesT11(t *testing.T) {
	p := newA1257Ports()
	p.pol = decided(policy.Permit, "")
	p.needs = true
	p.authorized = []string{tCreateCap}
	ev := a1257Ev(t, p, &dispFake{}, tCreateCap)
	ev.intent.Agent = &AgentActor{DelegationRef: "dlg_synth01"}
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev.svc.Rates = rf
	run(t, ev, decide.T3WritesEnabled)
	if !ev.late.needsWrite {
		t.Fatal("the step's own write was not seen at T3: the test would prove nothing")
	}
	d, trace := run(t, ev, decide.T11Policy)
	failedClosed(t, "an unverified step", d, trace, decide.T11Policy)
}
