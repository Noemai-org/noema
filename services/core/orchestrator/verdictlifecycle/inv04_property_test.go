package verdictlifecycle_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-04 as a property. Only Outcome's ACHIEVED verdict reaches an answered state, whatever sequence of verdicts the investigation is
// handed. Deep mode: `go test -run TestINV04... -rapid.checks=N`. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/verdictlifecycle"
)

func TestINV04OnlyAnAchievedVerdictEverReachesAnAnsweredStateWhateverTheSequence(t *testing.T) {
	rows := verdictlifecycle.Rows()
	answered := map[orchestrator.State]bool{"EXPLAINING": true, "COMPLETED": true}
	rapid.Check(t, func(t *rapid.T) {
		state := orchestrator.State("AWAITING_VERIFICATION")
		steps := rapid.IntRange(1, 6).Draw(t, "steps")
		for i := 0; i < steps; i++ {
			var here []verdictlifecycle.Row
			for _, r := range rows {
				if r.From == state {
					here = append(here, r)
				}
			}
			if len(here) == 0 {
				return
			}
			r := rapid.SampledFrom(here).Draw(t, "row")
			if answered[r.To] && r.Verdict != "ACHIEVED" {
				t.Fatalf("verdict %s moved %s to %s, an answered state", r.Verdict, r.From, r.To)
			}
			if r.Success != (r.Verdict == "ACHIEVED") {
				t.Fatalf("verdict %s has Success=%v", r.Verdict, r.Success)
			}
			state = r.To
		}
	})
}
