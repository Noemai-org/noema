package intake

// TRU-11, EXE-18 (REQ-TRU-012, REQ-TRU-010; INV-03; A2037): an hourly limit never blocks a handoff. What is exempt is what the write is, a step that follows a recorded ESCALATE; no capability is exempt by its name.
// Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

var everythingOver = map[string]bool{tCreateCap: true, tWriteCap: true}

func handoffStepEv(t *testing.T, rf *rateFake, disp *dispFake, capability string) *evaluation {
	t.Helper()
	ev, _ := writeEv(t, []string{capability}, rf)
	ev.svc.Escalation, ev.svc.Dispositions = planSet{tCreateCap: true}, disp
	ev.intent.CorrelationID = tCorr
	ev.step = &stepScope{capabilityID: capability, disposition: tDisp}
	return ev
}

func TestAStepOfARecordedHandoffIsNeverRateLimited(t *testing.T) {
	rf := &rateFake{over: everythingOver}
	ev := handoffStepEv(t, rf, goodDisposition(), tCreateCap)
	if _, stop, err := ev.rateLimited(context.Background(), decide.ResolvedIntent{}, []string{tCreateCap}); stop || err != nil || len(rf.asked) != 0 {
		t.Errorf("stopped %v, %v, the limit was asked %v; want the step to go on and the limit not asked", stop, err, rf.asked)
	}
}

// The same capability is limited when the step does not follow a recorded ESCALATE of this very intent, and another capability is limited even when it names one.
func TestOnlyAVerifiedHandoffStepIsExemptFromTheRate(t *testing.T) {
	other := goodDisposition()
	other.d.CorrelationID = "corr_synth02"
	for name, ev := range map[string]*evaluation{
		"a disposition not on the Record": handoffStepEv(t, &rateFake{over: everythingOver}, &dispFake{}, tCreateCap),
		"a disposition of another matter": handoffStepEv(t, &rateFake{over: everythingOver}, other, tCreateCap),
		"a capability outside the plan":   handoffStepEv(t, &rateFake{over: everythingOver}, goodDisposition(), tWriteCap),
	} {
		d, stop, err := ev.rateLimited(context.Background(), resolvedFor(t, ev), []string{ev.step.capabilityID})
		if !stop || err != nil || !reflect.DeepEqual(codes(d), []string{"RATE_LIMITED"}) {
			t.Errorf("%s: stopped %v, %v, %v; want REJECT RATE_LIMITED", name, stop, codes(d), err)
		}
	}
}

func TestAnUnreadableRecordIsNeverReadAsAnExemption(t *testing.T) {
	disp := goodDisposition()
	disp.err = errFault
	ev := handoffStepEv(t, &rateFake{}, disp, tCreateCap)
	if _, stop, err := ev.rateLimited(context.Background(), decide.ResolvedIntent{}, []string{tCreateCap}); stop || !errors.Is(err, errFault) {
		t.Errorf("stopped %v, %v; want the error", stop, err)
	}
}

// A first evaluation is not refused because the limit of a handoff's step is used up: it can grant no such step (the recorder refuses one with no disposition), and refusing here would keep the person from a handoff.
// The other capabilities of the set are asked as before.
func TestAFirstEvaluationIsNotLimitedByTheRateOfAHandoffStep(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, f := writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	ev.svc.Escalation = planSet{tCreateCap: true}
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "the handoff step's limit is used up", trace, decide.T11Policy)
	if len(rf.asked) != 1 || rf.asked[0].CapabilityID != tWriteCap {
		t.Errorf("asked %+v, want the other capability alone", rf.asked)
	}
	if f.gotQuery.CapabilityID != tCreateCap { // the last of the sorted set
		t.Errorf("the policy was last asked about %q: it judges every capability of the set, whatever the limit leaves out", f.gotQuery.CapabilityID)
	}
	rf.over = map[string]bool{tWriteCap: true}
	ev, _ = writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	ev.svc.Escalation = planSet{tCreateCap: true}
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "another capability over", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
}

func resolvedFor(t *testing.T, ev *evaluation) decide.ResolvedIntent {
	t.Helper()
	r, err := ev.resolved()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// What a person asks for is not the handoff: a request for the handoff's own step is asked about its limit like any other write (REQ-TRU-012, the sixth case within the hour).
func TestARequestForTheHandoffStepItselfIsHeldToItsRate(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, _ := writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	ev.svc.Escalation = planSet{tCreateCap: true}
	ev.capability = &Capability{ID: tCreateCap, Registered: true}
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "a direct ask over the limit", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
}
