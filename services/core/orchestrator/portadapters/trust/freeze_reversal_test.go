package trustport

// A794, A799, A800 (interim, relayed; REQ-RES-002; INV-12, INV-20): a freeze row carries a cause in its payload, CONTRADICTION or REVERSAL. A reversal freeze is lifted only by an
// operator-resolved decision that names the freeze row, appended by Trust with the Record first; no Trust escalation or resolution lifts it. A row with no cause (every row written before
// the member existed) reads as a contradiction; an unknown cause reads as unknown, which is frozen. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func (w *frzWorld) setCause(t *testing.T, cause reconcile.FreezeCause) {
	t.Helper()
	fs := reconcile.FreezeSet{TenantID: recTenant, CorrelationID: frzCorr, Target: frzTarget, RulesetID: "fin.recon.rules@2", RuleID: "R9@2", Evidence: []string{"ev_A1"}, Cause: cause}
	if err := w.row.RecordFreezeSet(recCtx(t), fs); err != nil {
		t.Fatal(err)
	}
}

func TestTheCauseIsInThePayloadOfTheFreezeRow(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, "") // empty reads as CONTRADICTION and is written as such
	if got := payloadOf(t, w.events(t)[0])["cause"]; got != "CONTRADICTION" {
		t.Errorf("cause %v; want CONTRADICTION written explicitly", got)
	}
	w2 := newFrzWorld(t)
	w2.setCause(t, reconcile.CauseReversal)
	if got := payloadOf(t, w2.events(t)[0])["cause"]; got != "REVERSAL" {
		t.Errorf("cause %v; want REVERSAL", got)
	}
}

func TestAReversalFreezeIsNotLiftedByATrustEscalationOrResolution(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseReversal)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 70))
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []reconcile.ClearedBy{reconcile.ClearedByEscalation, reconcile.ClearedByResolution} {
		if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: by, DecisionID: esc.DecisionID}); !errors.Is(err, ErrClearingDecision) {
			t.Errorf("%s: error %v; want ErrClearingDecision (a reversal freeze is never lifted automatically)", by, err)
		}
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded", got)
	}
}

func TestAReversalFreezeIsLiftedByAnOperatorDecisionNamingTheFreezeRow(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseReversal)
	set := w.events(t)[0]
	lift, err := reconcile.NewReversalCleared(recTenant, frzTarget, "ops-alice.example", set.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), lift); err != nil {
		t.Fatalf("the operator's decision was refused: %v", err)
	}
	if got := w.state(t); got != reconcile.FreezeCleared {
		t.Fatalf("state %v, want FreezeCleared", got)
	}
	ev := w.events(t)
	if len(ev) != 2 || ev[1].EventType != "CONTRADICTION_FREEZE_CLEARED" || ev[1].ObjectRef != frzTarget || ev[1].WrittenBy != "core-trust" || ev[1].Actor != "core-trust" || ev[1].CorrelationID != set.CorrelationID {
		t.Fatalf("Record events %+v; want the SET then a CLEARED by core-trust in the SET's investigation", ev)
	}
	p := payloadOf(t, ev[1])
	if p["cleared_by"] != "OPERATOR" || p["operator_id"] != "ops-alice.example" || p["freeze_row"] != set.EventID || p["cause"] != "REVERSAL" || p["target_ref"] != frzTarget {
		t.Errorf("CLEARED payload %v; want OPERATOR, the operator's name, the freeze row, the cause and the target", p)
	}
}

func TestAnOperatorDecisionNamingAnotherFreezeRowIsRefusedAndWritesNothing(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseReversal)
	lift, err := reconcile.NewReversalCleared(recTenant, frzTarget, "ops-alice.example", "evt_01NOTTHEFREEZEROW")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), lift); !errors.Is(err, ErrClearingDecision) {
		t.Fatalf("error %v; want ErrClearingDecision", err)
	}
	if got := w.state(t); got != reconcile.FreezeRecorded || len(w.events(t)) != 1 {
		t.Fatalf("state %v with %d freeze events; want FreezeRecorded and only the SET", got, len(w.events(t)))
	}
}

func TestAnOperatorDecisionDoesNotLiftAContradictionFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseContradiction)
	lift, err := reconcile.NewReversalCleared(recTenant, frzTarget, "ops-alice.example", w.events(t)[0].EventID)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), lift); !errors.Is(err, ErrClearingDecision) {
		t.Fatalf("error %v; want ErrClearingDecision (a contradiction freeze is lifted by a Trust decision, A794)", err)
	}
}

func TestARowWithNoCauseReadsAsContradictionAndStillClearsByEscalation(t *testing.T) {
	w := newFrzWorld(t)
	if err := w.row.append(recCtx(t), recTenant, chain.Event{TenantID: recTenant, CorrelationID: frzCorr, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventSet, ObjectRef: frzTarget,
		Payload: map[string]any{"target_ref": frzTarget, "ruleset_id": "fin.recon.rules@2", "rule_id": "R4@2", "evidence": []string{"ev_A1"}, "labels": []string{"x"}}}); err != nil {
		t.Fatal(err)
	}
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 71))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err != nil {
		t.Fatalf("a row with no cause was not read as a contradiction: %v", err)
	}
}

func TestARowWithAnUnknownCauseReadsAsUnknownWhichIsFrozen(t *testing.T) {
	w := newFrzWorld(t)
	if err := w.row.append(recCtx(t), recTenant, chain.Event{TenantID: recTenant, CorrelationID: frzCorr, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventSet, ObjectRef: frzTarget,
		Payload: map[string]any{"target_ref": frzTarget, "ruleset_id": "r@1", "rule_id": "R@1", "evidence": []string{}, "labels": []string{}, "cause": "OTHER"}}); err != nil {
		t.Fatal(err)
	}
	if got := w.state(t); got != reconcile.FreezeUnknown {
		t.Fatalf("state %v, want FreezeUnknown (an unknown cause is doubt, and doubt stays frozen)", got)
	}
}

// Written after the red (the adapter's own check, which the constructor's check does not cover): a lift built as a literal, skipping NewReversalCleared, is checked again.
func TestAnOperatorLiftBuiltByHandIsCheckedAgain(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseReversal)
	row := w.events(t)[0].EventID
	for name, lift := range map[string]reconcile.FreezeLift{
		"an operator with a space":    {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByOperator, Operator: "ops alice", FreezeRow: row},
		"no operator":                 {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByOperator, FreezeRow: row},
		"no freeze row":               {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByOperator, Operator: "ops-alice"},
		"a Trust decision id as well": {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByOperator, Operator: "ops-alice", FreezeRow: row, DecisionID: "dec_01J9X3"},
	} {
		if err := w.row.RecordFreezeCleared(recCtx(t), lift); !errors.Is(err, ErrClearingDecision) {
			t.Errorf("%s: error %v; want ErrClearingDecision", name, err)
		}
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded", got)
	}
}

// A802 and SR on 26d198bc (BD-05, AGENT-22): the clearing of a reversal freeze is written by `admin` through EL's route, never by Trust on the route's word. Trust refuses a lift by an
// operator even when it names an operator and the freeze row, and writes nothing.
func TestTrustRefusesAnOperatorLiftEvenWhenItNamesTheOperatorAndTheFreezeRow(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseReversal)
	set := w.events(t)[0]
	lift := reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedBy("OPERATOR"), Operator: "ops-alice.example", FreezeRow: set.EventID}
	if err := w.row.RecordFreezeCleared(recCtx(t), lift); !errors.Is(err, ErrClearingDecision) {
		t.Fatalf("error %v; want ErrClearingDecision (Trust does not write an operator's clearing, A802)", err)
	}
	if got := w.state(t); got != reconcile.FreezeRecorded || len(w.events(t)) != 1 {
		t.Fatalf("state %v with %d freeze events; want FreezeRecorded and only the SET", got, len(w.events(t)))
	}
}
