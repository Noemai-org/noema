package trustport

// EXP-01 (A783, REQ-RES-002, REQ-TRU-009; INV-20): the step source against the REAL freeze row on the real Record. The fakes of stepfacts_test.go answer for whatever target string they are
// asked; this file proves the two sides agree on the target string. The freeze row is written by reconcile.NewFreezeSet for the target a step names (the resource reference, the
// <vertical>.<kind>:<id> form, as in a step's TargetRef) and read back through FreezeRow by SealedSteps.StepFacts with the step's own TargetRef. The tests that use testpg run against a real
// PostgreSQL (CI has the pgsodium build, so they run there). All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// frzStepWorld is the freeze row world with the step source over the real row; the reconciliation is open, so the freeze row alone decides.
func frzStepWorld(t *testing.T) (*frzWorld, *SealedSteps, SealedSnapshot) {
	t.Helper()
	w := newFrzWorld(t)
	snap, p := svfWorld(t)
	s, err := NewSealedSteps(SealedStepsConfig{Mapping: svfMapping(t), Payloads: p, Reconciler: svfOpen(), Freeze: w.row})
	if err != nil {
		t.Fatal(err)
	}
	return w, s, snap
}

// setFreezeFor records a freeze the way the reconciliation does: NewFreezeSet from a contradictory result of the target, then the real row's RecordFreezeSet.
func (w *frzWorld) setFreezeFor(t *testing.T, target string) {
	t.Helper()
	fs, err := reconcile.NewFreezeSet(recTenant, target, "fin.recon.rules@2", reconcile.Result{Classification: reconcile.ContradictoryState, RuleID: "R4@2"})
	if err != nil {
		t.Fatal(err)
	}
	fs.CorrelationID = frzCorr
	if err := w.row.RecordFreezeSet(recCtx(t), fs); err != nil {
		t.Fatal(err)
	}
}

// A freeze recorded for the target a step names stops that step, read through the real row with the step's own TargetRef; a step on any other target is not stopped (INV-20, EC-E2).
func TestAFreezeRecordedForTheStepsTargetStopsTheStepAndNoOtherThroughTheRealRow(t *testing.T) {
	w, s, snap := frzStepWorld(t)
	step := svfStep()
	if _, err := s.StepFacts(recCtx(t), snap, step); err != nil {
		t.Fatalf("before any freeze: %v", err)
	}
	w.setFreezeFor(t, step.TargetRef)
	if _, err := s.StepFacts(recCtx(t), snap, step); !errors.Is(err, ErrStepPermission) {
		t.Fatalf("a step on the frozen target %q: err %v, want ErrStepPermission", step.TargetRef, err)
	}
	other := step
	other.TargetRef = "fin.transaction:TX99999"
	if _, err := s.StepFacts(recCtx(t), snap, other); err != nil {
		t.Fatalf("a step on another target %q: %v, want a permission", other.TargetRef, err)
	}
}

// The freeze row is read for the step's own target string: a freeze recorded for the bare identifier does not freeze the step whose target is the resource reference. The strings are
// compared whole and never fuzzily, so the writer of a freeze row must use the reference form a step carries (this test pins that rule).
func TestAFreezeRecordedForADifferentFormOfTheTargetDoesNotFreezeTheStep(t *testing.T) {
	w, s, snap := frzStepWorld(t)
	w.setFreezeFor(t, "TX88213")
	if _, err := s.StepFacts(recCtx(t), snap, svfStep()); err != nil {
		t.Fatalf("a freeze for the bare identifier froze the step on %q: %v", recTarget, err)
	}
}

// A recorded freeze holds the step until a recorded escalation clears it, and a new freeze after the clearing holds it again; the real row's states carry through the step source.
func TestTheRealRowsFreezeHoldsTheStepUntilClearedAndAgainAfterANewOne(t *testing.T) {
	w, s, snap := frzStepWorld(t)
	step := svfStep()
	w.setFreezeFor(t, step.TargetRef)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 52))
	if err != nil || esc.DecisionID == "" {
		t.Fatalf("the escalation: %+v %v", esc, err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: step.TargetRef, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StepFacts(recCtx(t), snap, step); err != nil {
		t.Fatalf("after the clearing: %v, want a permission", err)
	}
	w.setFreezeFor(t, step.TargetRef)
	if _, err := s.StepFacts(recCtx(t), snap, step); !errors.Is(err, ErrStepPermission) {
		t.Fatalf("after a new freeze: err %v, want ErrStepPermission", err)
	}
}
