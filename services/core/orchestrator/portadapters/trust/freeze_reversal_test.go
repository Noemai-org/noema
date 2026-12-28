package trustport

// A794, A799, A800 (interim, relayed; REQ-RES-002; INV-12, INV-20): a freeze row carries a cause in its payload, CONTRADICTION or REVERSAL. A compensation freeze is lifted only by an
// operator-resolved decision, which `admin` writes through EL's route (A802), never Trust; no Trust escalation or resolution lifts it. A row with no cause (every row written before
// the member existed) reads as a contradiction; an unknown cause reads as unknown, which is frozen. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func (w *frzWorld) setCause(t *testing.T, cause reconcile.FreezeCause) {
	t.Helper()
	fs := reconcile.FreezeSet{TenantID: recTenant, CorrelationID: frzCorr, Target: frzTarget, RulesetID: "sim.recon.rules@2", RuleID: "R9@2", Evidence: []string{"ev_A1"}, Cause: cause}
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
	w2.setCause(t, reconcile.CauseCompensation)
	if got := payloadOf(t, w2.events(t)[0])["cause"]; got != "REVERSAL" {
		t.Errorf("cause %v; want REVERSAL", got)
	}
}

func TestACompensationFreezeIsNotLiftedByATrustEscalationOrResolution(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseCompensation)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 70))
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []reconcile.ClearedBy{reconcile.ClearedByEscalation, reconcile.ClearedByResolution} {
		if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: by, DecisionID: esc.DecisionID}); !errors.Is(err, ErrClearingDecision) {
			t.Errorf("%s: error %v; want ErrClearingDecision (a compensation freeze is never lifted automatically)", by, err)
		}
	}
	if got := w.state(t); got != reconcile.FreezeCompensated {
		t.Fatalf("state %v, want FreezeCompensated", got)
	}
}

func TestARowWithNoCauseReadsAsContradictionAndStillClearsByEscalation(t *testing.T) {
	w := newFrzWorld(t)
	if err := w.row.append(recCtx(t), recTenant, chain.Event{TenantID: recTenant, CorrelationID: frzCorr, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventSet, ObjectRef: frzTarget,
		Payload: map[string]any{"target_ref": frzTarget, "ruleset_id": "sim.recon.rules@2", "rule_id": "R4@2", "evidence": []string{"ev_A1"}, "labels": []string{"x"}}}); err != nil {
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

// A802 and SR on 26d198bc (BD-05, AGENT-22): the clearing of a compensation freeze is written by `admin` through EL's route, never by Trust on the route's word. Trust refuses a lift by an
// operator, whatever else it carries, for a compensation freeze and for a contradiction freeze, and writes nothing.
func TestTrustRefusesAnOperatorLiftAndWritesNothing(t *testing.T) {
	for name, cause := range map[string]reconcile.FreezeCause{"a compensation freeze": reconcile.CauseCompensation, "a contradiction freeze": reconcile.CauseContradiction} {
		w := newFrzWorld(t)
		w.setCause(t, cause)
		for lname, by := range map[string]reconcile.ClearedBy{"OPERATOR": "OPERATOR", "empty": "", "unknown": "ADMIN"} {
			lift := reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: by, DecisionID: "dec_01J9X3"}
			if err := w.row.RecordFreezeCleared(recCtx(t), lift); !errors.Is(err, ErrClearingDecision) {
				t.Errorf("%s, by %s: error %v; want ErrClearingDecision (Trust does not write an operator's clearing, A802)", name, lname, err)
			}
		}
		want := map[reconcile.FreezeCause]reconcile.RecordedFreeze{reconcile.CauseCompensation: reconcile.FreezeCompensated, reconcile.CauseContradiction: reconcile.FreezeRecorded}[cause]
		if got := w.state(t); got != want || len(w.events(t)) != 1 {
			t.Fatalf("%s: state %v with %d freeze events; want %v and only the SET", name, got, len(w.events(t)), want)
		}
	}
}
