package intake

// GW1 (A1377, N3; REQ-CAP-006, INV-02, INV-12, AGENT-09; SYNTHETIC): the facts the pack declares from sealed evidence reach the plan the Planner is asked for, the plan the confirmation is bound to
// and nothing else supplies them: a step's fact of the same name is replaced, none are made up, and a reconciliation that gave none leaves a param that names one unplannable.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestTheSealedFactsAreTheOnlySourceOfTheFactsTheyName(t *testing.T) {
	in := map[string]string{"pending_text": "forged@example.test", "keep": "k"}
	out := WithSealedFacts(in, map[string]string{"pending_text": "sealed@example.test", "pending_digest": "d"})
	if out["pending_text"] != "sealed@example.test" || out["pending_digest"] != "d" || out["keep"] != "k" {
		t.Fatalf("facts = %v", out)
	}
	if in["pending_text"] != "forged@example.test" {
		t.Fatal("the input map was changed")
	}
	if got := WithSealedFacts(map[string]string{"a": "1"}, nil); got["a"] != "1" || len(got) != 1 {
		t.Fatalf("none sealed: facts = %v", got)
	}
}

func TestASealedFactNeverReplacesTheOriginalMagnitudeFacts(t *testing.T) {
	out := WithSealedFacts(map[string]string{OriginalMagnitudeFact: "5"}, map[string]string{OriginalMagnitudeFact: "9999", "x": "y"})
	if out[OriginalMagnitudeFact] != "5" || out["x"] != "y" {
		t.Fatalf("facts = %v", out)
	}
}

func TestTheReconciliationsSealedFactsReachThePlanRequestAndTheFreshBinding(t *testing.T) {
	ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: false}})
	ev.sealedFacts = map[string]string{"pending_text": "sealed@example.test"}
	if got := ev.planRequest().Facts["pending_text"]; got != "sealed@example.test" {
		t.Fatalf("plan request fact = %q", got)
	}
	b := ev.freshBinding()
	if b.SealedFacts == nil || b.SealedFacts.Facts["pending_text"] != "sealed@example.test" {
		t.Fatalf("fresh binding facts = %v", b.SealedFacts)
	}
	b.SealedFacts.Facts["pending_text"] = "changed"
	if ev.sealedFacts["pending_text"] != "sealed@example.test" {
		t.Fatal("the binding shares the evaluation's map")
	}
}

func TestT10KeepsTheReconciliationsSealedFactsAndCopiesThem(t *testing.T) {
	given := map[string]string{"pending_text": "sealed@example.test"}
	f := &fake{rec: Reconciliation{Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tUnknownRsn, SealedFacts: given}}
	ev := newEv(t, f)
	run(t, ev, decide.T10Reconciliation)
	if ev.sealedFacts["pending_text"] != "sealed@example.test" {
		t.Fatalf("kept facts = %v", ev.sealedFacts)
	}
	given["pending_text"] = "changed"
	if ev.sealedFacts["pending_text"] != "sealed@example.test" {
		t.Fatal("the evaluation shares the adapter's map")
	}
}
