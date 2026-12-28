package intake

// A1290 (REQ-AUD-001, REQ-RES-001, REQ-AMB-002; RES-02): what T7 ranked and T10 reconciled goes to the Recorder with the decision, and only when the step ran in this evaluation. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestT10KeepsWhatItReconciledForTheRecordWithTheStatusOfTheSealedItems(t *testing.T) {
	f := &fake{rec: Reconciliation{Classification: reconcile.SuccessConfirmed, FactStatus: "KNOWN", Source: "mock-source"}}
	ev := newEv(t, f)
	run(t, ev, decide.T10Reconciliation)
	want := RecordReconciliation{Classification: string(reconcile.SuccessConfirmed), FactStatus: "KNOWN", Source: "mock-source"}
	if ev.reconciliation == nil || *ev.reconciliation != want {
		t.Fatalf("T10 kept %+v, want %+v", ev.reconciliation, want)
	}
}

func TestT10KeepsNothingForTheRecordWhenTheAdapterNamesNoFactStatus(t *testing.T) {
	f := &fake{rec: Reconciliation{Classification: reconcile.SuccessConfirmed}}
	ev := newEv(t, f)
	run(t, ev, decide.T10Reconciliation)
	if ev.reconciliation != nil {
		t.Fatalf("T10 kept %+v with no fact status to say", ev.reconciliation)
	}
}

func TestADecisionCarriesTheEventsOfTheStepsThatRanAndNoOthers(t *testing.T) {
	f := newFake13()
	ev := newEval13(t, f)
	ev.resolution = &RecordResolution{SetID: "cns_synth0001", Resolution: candidaterank.Resolution{State: candidaterank.AutoResolved}}
	ev.reconciliation = &RecordReconciliation{Classification: string(reconcile.SuccessConfirmed), FactStatus: "KNOWN"}
	run13(t, ev)
	got := rec0(t, f)
	if got.Resolution == nil || got.Resolution.SetID != "cns_synth0001" || got.Reconciliation == nil || got.Reconciliation.FactStatus != "KNOWN" {
		t.Fatalf("the Record request carries %+v and %+v, want both events of the steps that ran", got.Resolution, got.Reconciliation)
	}
	g := newFake13()
	run13(t, newEval13(t, g))
	if r := rec0(t, g); r.Resolution != nil || r.Reconciliation != nil {
		t.Fatalf("the Record request carries %+v and %+v for steps that did not run", r.Resolution, r.Reconciliation)
	}
}
