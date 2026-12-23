package reconcile_test

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// REC-14 (c) (REQ-AUD-001, REQ-RES-001; INV-04, INV-20): a CONTRADICTORY fact never supports a settled answer. Over seeded evidence sets and the shipped rule set, no settled answer rests on such a
// fact, and a settled answer whose own facts become CONTRADICTORY is settled no more. It says nothing about a CONTRADICTORY fact that stands beside the KNOWN ones (status/REC-14.md). SYNTHETIC.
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
