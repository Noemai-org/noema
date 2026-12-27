package intake

// A2315 (OD-P-326, over A1256; REQ-TRU-010, REQ-TRU-002, REQ-RES-001; INV-03, INV-16): the normal handoff follows a failed evaluation. A step of the pack's escalation plan whose disposition is a
// recorded ESCALATE of the same intent and correlation with the reason EVALUATION_FAILED passes T10's escalate branch whatever escalating reason the fresh read finds, because that decision read nothing. Every
// other refusal of A1256 stays: a frozen target, a contradiction, a capability outside the plan, a disposition not on the Record or of another intent, correlation or outcome. Every value is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func failedEvaluation(mut func(*dispFake)) *dispFake {
	d := goodDisposition()
	d.d.ReasonCodes = []string{"EVALUATION_FAILED"}
	if mut != nil {
		mut(d)
	}
	return d
}

func TestA2315AStepOfAFailedEvaluationPassesT10WhateverTheFreshReadEscalatesWith(t *testing.T) {
	for name, rec := range map[string]Reconciliation{
		"a read that escalates with the pack's reason":    unknownOutcome,
		"a read that escalates with another pack reason":  {Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tPackCode + "_other"},
		"a possible duplicate the pack sends to a person": {Classification: reconcile.PossibleDuplicate, EscalateReason: tPackCode},
	} {
		disp := failedEvaluation(nil)
		_, trace := stepAtT10(t, rec, disp, tCreateCap)
		wentOn(t, name, trace, decide.T10Reconciliation)
		if len(disp.asked) != 1 || disp.asked[0] != tTenant+"/"+tDisp {
			t.Errorf("%s: the Record was asked %v, want the disposition of the session's tenant", name, disp.asked)
		}
	}
}

func TestA2315AFailedEvaluationGivesNoWiderPassThanA1256Allows(t *testing.T) {
	for name, c := range map[string]struct {
		rec  Reconciliation
		disp *dispFake
		cap  string
	}{
		"a disposition not on the Record":        {unknownOutcome, &dispFake{}, tCreateCap},
		"a disposition for another intent":       {unknownOutcome, failedEvaluation(func(d *dispFake) { d.d.IntentID = "int_synth0002" }), tCreateCap},
		"a disposition for another correlation":  {unknownOutcome, failedEvaluation(func(d *dispFake) { d.d.CorrelationID = "corr_synth02" }), tCreateCap},
		"a disposition that is not an ESCALATE":  {unknownOutcome, failedEvaluation(func(d *dispFake) { d.d.Outcome = "REJECT" }), tCreateCap},
		"a capability outside the plan":          {unknownOutcome, failedEvaluation(nil), tWriteCap},
		"a frozen target":                        {Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, EscalateReason: tUnknownRsn}, failedEvaluation(nil), tCreateCap},
		"a contradiction on a target not frozen": {Reconciliation{Classification: reconcile.ContradictoryState, EscalateReason: tUnknownRsn}, failedEvaluation(nil), tCreateCap},
		"no Dispositions port":                   {unknownOutcome, nil, tCreateCap},
	} {
		d, trace := stepAtT10(t, c.rec, c.disp, c.cap)
		if d.Outcome() != decide.Escalate || trace[len(trace)-1].Step != decide.T10Reconciliation || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s, trace %v; want ESCALATE at T10", name, d.Outcome(), trace)
		}
	}
}
