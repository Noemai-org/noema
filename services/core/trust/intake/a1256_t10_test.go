package intake

// A1256 (interim; REQ-TRU-010, REQ-TRU-002, REQ-RES-001; INV-03, INV-16): a continuation of the pack's escalation plan passes T10's escalate branch only when the disposition it names is
// a recorded ESCALATE of the same intent and correlation, for the same reason T10 finds now, and the target is not frozen. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	tDisp       = "dec_synth0900"
	tCorr       = "corr_synth01"
	tUnknownRsn = tPackCode
)

type dispFake struct {
	d     RecordedDisposition
	found bool
	err   error
	asked []string
}

func (f *dispFake) Recorded(_ context.Context, tenantID, id string) (RecordedDisposition, bool, error) {
	f.asked = append(f.asked, tenantID+"/"+id)
	return f.d, f.found, f.err
}

type planSet map[string]bool

func (p planSet) Contains(id string) bool { return p[id] }

func goodDisposition() *dispFake {
	return &dispFake{found: true, d: RecordedDisposition{Outcome: "ESCALATE", IntentID: tIntentID, CorrelationID: tCorr, ReasonCodes: []string{tUnknownRsn}}}
}

// stepAtT10 is a continuation of capability cap that follows disposition tDisp, over a target whose reconciliation escalates with tUnknownRsn.
func stepAtT10(t *testing.T, rec Reconciliation, disp *dispFake, cap string) (decide.Decision, []decide.TraceEntry) {
	t.Helper()
	f := &fake{rec: rec}
	ev := newEv(t, f)
	ev.svc.Escalation = planSet{tCreateCap: true}
	if disp != nil {
		ev.svc.Dispositions = disp
	}
	ev.intent.CorrelationID = tCorr
	ev.step = &stepScope{capabilityID: cap, disposition: tDisp}
	return run(t, ev, decide.T10Reconciliation)
}

var unknownOutcome = Reconciliation{Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tUnknownRsn}

func TestA1256AContinuationWithAMatchingRecordedDispositionPassesT10(t *testing.T) {
	disp := goodDisposition()
	_, trace := stepAtT10(t, unknownOutcome, disp, tCreateCap)
	wentOn(t, "matching disposition", trace, decide.T10Reconciliation)
	if len(disp.asked) != 1 || disp.asked[0] != tTenant+"/"+tDisp {
		t.Errorf("the Record was asked %v, want the disposition of the session's tenant", disp.asked)
	}
}

func TestA1256EachOtherCaseStillEscalatesAtT10(t *testing.T) {
	other := func(mut func(*dispFake)) *dispFake { d := goodDisposition(); mut(d); return d }
	for name, c := range map[string]struct {
		rec  Reconciliation
		disp *dispFake
		cap  string
	}{
		"a different reason":                    {Reconciliation{Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tPackCode + "_other"}, goodDisposition(), tCreateCap},
		"the reason of a failed evaluation":     {unknownOutcome, other(func(d *dispFake) { d.d.ReasonCodes = []string{"EVALUATION_FAILED"} }), tCreateCap}, // A2315 gives it no wider pass (status/OUT-04.md)
		"a disposition not on the Record":       {unknownOutcome, &dispFake{}, tCreateCap},
		"a disposition for another intent":      {unknownOutcome, other(func(d *dispFake) { d.d.IntentID = "int_synth0002" }), tCreateCap},
		"a disposition for another correlation": {unknownOutcome, other(func(d *dispFake) { d.d.CorrelationID = "corr_synth02" }), tCreateCap},
		"a disposition that is not an ESCALATE": {unknownOutcome, other(func(d *dispFake) { d.d.Outcome = "REJECT" }), tCreateCap},
		"a capability outside the plan":         {unknownOutcome, goodDisposition(), tWriteCap},
		"a frozen target":                       {Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, EscalateReason: tUnknownRsn}, goodDisposition(), tCreateCap},
		"no Dispositions port":                  {unknownOutcome, nil, tCreateCap},
	} {
		d, trace := stepAtT10(t, c.rec, c.disp, c.cap)
		if d.Outcome() != decide.Escalate || trace[len(trace)-1].Step != decide.T10Reconciliation || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s, trace %v; want ESCALATE at T10", name, d.Outcome(), trace)
		}
	}
}

func TestA1256ARecordThatCannotBeReadFailsTheStepClosed(t *testing.T) {
	disp := goodDisposition()
	disp.err = errors.New("record unavailable")
	d, trace := stepAtT10(t, unknownOutcome, disp, tCreateCap)
	failedClosed(t, "unreadable disposition", d, trace, decide.T10Reconciliation)
}

func TestA1256TheFirstEvaluationIsUnchanged(t *testing.T) {
	f := &fake{rec: unknownOutcome}
	ev := newEv(t, f)
	ev.svc.Escalation, ev.svc.Dispositions = planSet{tCreateCap: true}, goodDisposition()
	ev.intent.CorrelationID = tCorr
	d, trace := run(t, ev, decide.T10Reconciliation)
	if d.Outcome() != decide.Escalate || trace[len(trace)-1].Result != decide.StepTerminal {
		t.Fatalf("%s %v; a first evaluation must still escalate at T10", d.Outcome(), trace)
	}
}

// A1965, US-14 (REQ-RES-002): on a contradiction a step of the pack's handoff plan goes on when the pack lists its capability for a frozen target and the Record holds its ESCALATE. After a
// confirmed compensation the same step is stopped, and so is one the pack does not list.
func TestA1965AListedStepGoesOnDuringAContradictionAndNeverAfterACompensation(t *testing.T) {
	contradiction := func(allowed ...string) Reconciliation {
		return Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, AllowedUnderFreeze: allowed, EscalateReason: tUnknownRsn}
	}
	step := func(rec Reconciliation, disp *dispFake) (decide.Decision, []decide.TraceEntry) { // T4 has asked for the step's own capability (A1257)
		ev := newEv(t, &fake{rec: rec}).withCapability(tCreateCap)
		ev.svc.Escalation, ev.svc.Dispositions = planSet{tCreateCap: true}, disp
		ev.intent.CorrelationID, ev.step = tCorr, &stepScope{capabilityID: tCreateCap, disposition: tDisp}
		return run(t, ev, decide.T10Reconciliation)
	}
	_, trace := step(contradiction(tCreateCap), goodDisposition())
	wentOn(t, "a contradiction, a listed step", trace, decide.T10Reconciliation)
	for name, c := range map[string]struct {
		rec  Reconciliation
		disp *dispFake
	}{
		"not listed":               {contradiction(tWriteCap), goodDisposition()},
		"the pack names no step":   {contradiction(), goodDisposition()}, // AllowedUnderFreeze is absent: a frozen target lets nothing go on (A2119, A2171)
		"listed, no disposition":   {contradiction(tCreateCap), &dispFake{}},
		"listed, and compensated":  {Reconciliation{Classification: reconcile.CompensationConfirmed, AllowedUnderFreeze: []string{tCreateCap}, EscalateReason: tUnknownRsn}, goodDisposition()},
		"compensated, no reason":   {Reconciliation{Classification: reconcile.CompensationConfirmed, AllowedUnderFreeze: []string{tCreateCap}}, goodDisposition()},
		"another reason on record": {Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, AllowedUnderFreeze: []string{tCreateCap}, EscalateReason: tPackCode + "_other"}, goodDisposition()},
	} {
		d, trace := step(c.rec, c.disp)
		if d.Outcome() != decide.Escalate || trace[len(trace)-1].Step != decide.T10Reconciliation || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s, trace %v; want ESCALATE at T10", name, d.Outcome(), trace)
		}
	}
}

// SR's note 6 on noema#1511 (A1256, INV-16): a hand mutant of each guard of the pass found two guards no case reached on its own: the frozen guard (the frozen case also said
// "contradiction") and the contradiction guard (that case was also frozen). Each is now a case with only that one reason.
func TestA1256AFrozenTargetAloneAndAContradictionAloneStillEscalateAtT10(t *testing.T) {
	for name, rec := range map[string]Reconciliation{
		"frozen and not a contradiction":      {Classification: reconcile.ExecutionOutcomeUnknown, Frozen: true, EscalateReason: tUnknownRsn},
		"a contradiction and not frozen":      {Classification: reconcile.ContradictoryState, EscalateReason: tUnknownRsn},
		"a confirmed compensation freezes it": {Classification: reconcile.CompensationConfirmed, EscalateReason: tUnknownRsn},
	} {
		d, trace := stepAtT10(t, rec, goodDisposition(), tCreateCap)
		if d.Outcome() != decide.Escalate || trace[len(trace)-1].Step != decide.T10Reconciliation || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s, trace %v; want ESCALATE at T10", name, d.Outcome(), trace)
		}
	}
}
