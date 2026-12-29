package intake

// RES-02, RES-04 (REQ-RES-002, INV-16, INV-20; A793, A794): what T10 asks the Recorder to freeze, and when it asks for nothing. All data is SYNTHETIC.

import (
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func freezeBasis(c reconcile.Classification) *reconcile.FreezeBasis {
	return &reconcile.FreezeBasis{RulesetID: "syn.recon.rules@1", Result: reconcile.Result{Classification: c, RuleID: "R1@1", Contributing: []string{"ev_1/a", "ev_2/b"}}}
}

// runFreeze runs T10 over rec for an intent of the target and returns the evaluation and its decision.
func runFreeze(t *testing.T, rec Reconciliation, target string) (*evaluation, decide.Decision) {
	t.Helper()
	ev := newEv(t, &fake{rec: rec})
	ev.intent.TargetRef, ev.intent.CorrelationID = target, "corr_synth0001"
	d, _ := run(t, ev, decide.T10Reconciliation)
	return ev, d
}

func TestT10AsksForTheFreezeRowOfEachFreezingClassificationWithItsOwnCause(t *testing.T) {
	for class, cause := range map[reconcile.Classification]reconcile.FreezeCause{
		reconcile.ContradictoryState: reconcile.CauseContradiction, reconcile.CompensationConfirmed: reconcile.CauseCompensation} {
		ev, _ := runFreeze(t, Reconciliation{Classification: class, FactStatus: "KNOWN", EscalateReason: "syn.reason.x", FreezeBasis: freezeBasis(class)}, "syn.item:T1")
		f := ev.freeze
		if f == nil {
			t.Fatalf("%s: T10 asked for no freeze row", class)
		}
		if f.TenantID != tTenant || f.CorrelationID != "corr_synth0001" || f.Target != "syn.item:T1" || f.Cause != cause || f.RuleID != "R1@1" || f.RulesetID != "syn.recon.rules@1" ||
			!slices.Equal(f.Evidence, []string{"ev_1/a", "ev_2/b"}) {
			t.Errorf("%s: freeze %+v", class, *f)
		}
	}
}

// The freeze goes with whatever decision the evaluation records, and with none when T10 asked for none.
func TestTheRecordRequestCarriesTheFreezeT10AskedFor(t *testing.T) {
	f := newFake13()
	ev := newEval13(t, f)
	want := &reconcile.FreezeSet{Target: "syn.item:T1"}
	ev.freeze = want
	run13(t, ev)
	if rec0(t, f).Freeze != want {
		t.Fatalf("the Record request carries %+v, want the freeze T10 asked for", rec0(t, f).Freeze)
	}
	g := newFake13()
	run13(t, newEval13(t, g))
	if r := rec0(t, g); r.Freeze != nil {
		t.Fatalf("the Record request carries %+v, want none", r.Freeze)
	}
}

func TestT10AsksForNoFreezeRowWhereNothingFreezesOrThereIsNoTarget(t *testing.T) {
	for name, c := range map[string]struct {
		rec    Reconciliation
		target string
	}{
		"agreement":           {Reconciliation{Classification: reconcile.SuccessConfirmed, FactStatus: "KNOWN"}, "syn.item:T1"},
		"an unknown outcome":  {Reconciliation{Classification: reconcile.ExecutionOutcomeUnknown, FactStatus: "KNOWN", EscalateReason: "syn.reason.x"}, "syn.item:T1"},
		"no target to freeze": {Reconciliation{Classification: reconcile.ContradictoryState, FactStatus: "KNOWN", EscalateReason: "syn.reason.x", FreezeBasis: freezeBasis(reconcile.ContradictoryState)}, ""},
	} {
		if ev, d := runFreeze(t, c.rec, c.target); ev.freeze != nil || d.Outcome() == decide.Unknown && name != "agreement" {
			t.Errorf("%s: freeze %+v, outcome %s", name, ev.freeze, d.Outcome())
		}
	}
}

// INV-16: a freezing classification that does not say what it rests on, or says another one, ends the evaluation: never a decision without its freeze row.
func TestT10FailsClosedWhenAFreezingReconciliationHasNoBasis(t *testing.T) {
	for name, basis := range map[string]*reconcile.FreezeBasis{"none": nil, "of another classification": freezeBasis(reconcile.CompensationConfirmed),
		"with no rule set": {Result: reconcile.Result{Classification: reconcile.ContradictoryState, RuleID: "R1@1"}}} {
		ev, d := runFreeze(t, Reconciliation{Classification: reconcile.ContradictoryState, FactStatus: "KNOWN", EscalateReason: "syn.reason.x", FreezeBasis: basis}, "syn.item:T1")
		if d.Outcome() != decide.Unknown || ev.freeze != nil {
			t.Errorf("a basis %s: outcome %s, freeze %+v; want UNKNOWN and none", name, d.Outcome(), ev.freeze)
		}
	}
}

// A1966: the row says which evidence the freeze was found on: the content digest T9 read, the one value that is the same for the same facts under new evidence IDs. An empty one stays empty.
func TestTheFreezeNamesTheContentOfTheEvidenceItWasFoundOn(t *testing.T) {
	for _, content := range []string{"sha256:" + strings.Repeat("a", 64), ""} {
		ev := newEv(t, &fake{rec: Reconciliation{Classification: reconcile.CompensationConfirmed, FactStatus: "KNOWN", FreezeBasis: freezeBasis(reconcile.CompensationConfirmed)}})
		ev.intent.TargetRef, ev.intent.CorrelationID, ev.confirmationBindingEvidenceHash = "syn.item:T1", "corr_synth0001", content
		run(t, ev, decide.T10Reconciliation)
		if ev.freeze == nil || ev.freeze.EvidenceContentHash != content {
			t.Errorf("freeze %+v, want the evidence content %q", ev.freeze, content)
		}
	}
}
