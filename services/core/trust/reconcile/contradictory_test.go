package reconcile_test

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// REC-14 (c) (REQ-AUD-001, REQ-RES-001; INV-04, INV-20): a CONTRADICTORY fact never supports a settled answer. Over seeded evidence sets and the shipped rule set, no settled answer rests on such a
// fact, and a settled answer whose own facts become CONTRADICTORY is settled no more. SYNTHETIC.
func TestAContradictoryFactNeverSupportsASettledAnswer(t *testing.T) {
	rs := theRuleSet(t)
	r := rand.New(rand.NewSource(seed))
	settled, beside := 0, 0
	for i := 0; i < 20*sets; i++ {
		set := randomSet(r)
		a := ask(rs, set)
		if a.err != "" || !a.res.Classification.IsTerminal() {
			continue
		}
		settled++
		var support []reconcile.Evidence
		for _, e := range set {
			if !slices.Contains(a.res.Contributing, e.ID) {
				if e.Status == reconcile.Contradictory {
					beside++
				}
				continue
			}
			if e.Status == reconcile.Contradictory {
				t.Fatalf("set %d: %s rests on %s, which is CONTRADICTORY", i, a.res.Classification, e.ID)
			}
			e.Status = reconcile.Contradictory
			support = append(support, e)
		}
		if b := ask(rs, support); b.err != "" || b.res.Classification.IsTerminal() {
			t.Fatalf("set %d: %s stands on CONTRADICTORY facts alone (%q)", i, b.res.Classification, b.err)
		}
	}
	if settled < 50 || beside == 0 {
		t.Fatalf("the sets reached %d settled answers, %d with a CONTRADICTORY fact beside: too few to prove anything", settled, beside)
	}
}

// leavesTheQuestionOpen are the classifications that already say the state is not known. Every other one is an answer or looks like one (A659, A1974).
var leavesTheQuestionOpen = []reconcile.Classification{reconcile.ContradictoryState, reconcile.PossibleDuplicate, reconcile.Partial, reconcile.ExecutionOutcomeUnknown,
	reconcile.EventOrderUncertain, reconcile.InsufficientEvidence}

// A1974 (REQ-RES-001; INV-04, INV-20): a REQUIRED fact that is CONTRADICTORY stops a settled answer, however many KNOWN facts settle it, and the answer cites the fact. One that is not required
// stops nothing. Over seeded evidence sets and the shipped rule set. SYNTHETIC.
func TestARequiredContradictoryFactBesideKnownOnesStopsASettledAnswer(t *testing.T) {
	rs := theRuleSet(t)
	r := rand.New(rand.NewSource(seed))
	stopped, kept := 0, 0
	for i := 0; i < 20*sets; i++ {
		set := randomSet(r)
		var known []reconcile.Evidence
		for _, e := range set {
			if e.Status == reconcile.Known {
				known = append(known, e)
			}
		}
		before := ask(rs, known)
		if before.err != "" || slices.Contains(leavesTheQuestionOpen, before.res.Classification) {
			continue
		}
		fact := reconcile.Evidence{ID: "evd_disputed", Source: "src_0", Entity: entities[0], Status: reconcile.Contradictory, EffectiveAt: 950, ExpiresAt: 1101, Required: true}
		after := ask(rs, append(slices.Clone(known), fact))
		if after.err != "" || after.res.Classification != reconcile.InsufficientEvidence || !slices.Contains(after.res.Contributing, fact.ID) || after.res.ValidUntil > fact.ExpiresAt || after.res.Frozen() {
			t.Fatalf("set %d: %s, and with a required CONTRADICTORY fact beside it %+v %q; want INSUFFICIENT_EVIDENCE that cites the fact", i, before.res.Classification, after.res, after.err)
		}
		stopped++
		fact.Required = false
		if other := ask(rs, append(slices.Clone(known), fact)); other.err != "" || other.res.Classification != before.res.Classification {
			t.Fatalf("set %d: a fact that is not required turned %s into %+v %q", i, before.res.Classification, other.res, other.err)
		}
		kept++
	}
	if stopped < 50 || kept != stopped {
		t.Fatalf("%d settled answers were stopped: too few to prove anything", stopped)
	}
}

// A1974: a classification that already leaves the question open is not made weaker: a contradiction still freezes, and keeps its pair.
func TestARequiredContradictoryFactDoesNotHideAnAnswerThatAlreadyStops(t *testing.T) {
	rs := theRuleSet(t)
	r := rand.New(rand.NewSource(seed))
	seen := map[reconcile.Classification]bool{}
	for i := 0; i < 20*sets; i++ {
		set := randomSet(r)
		before := ask(rs, set)
		if before.err != "" || !slices.Contains(leavesTheQuestionOpen, before.res.Classification) || before.res.Classification == reconcile.InsufficientEvidence {
			continue
		}
		seen[before.res.Classification] = true
		after := ask(rs, append(slices.Clone(set), reconcile.Evidence{ID: "evd_disputed", Source: "src_0", Entity: entities[0], Status: reconcile.Contradictory, EffectiveAt: 950, ExpiresAt: 1400, Required: true}))
		if after.err != "" || after.res.Classification != before.res.Classification || !slices.Equal(after.res.Contradictions, before.res.Contradictions) {
			t.Fatalf("set %d: %s became %+v %q", i, before.res.Classification, after.res, after.err)
		}
	}
	if !seen[reconcile.ContradictoryState] || len(seen) < 2 {
		t.Fatalf("the sets reached only %v", seen)
	}
}
