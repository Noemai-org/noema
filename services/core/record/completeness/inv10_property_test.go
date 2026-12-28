package completeness_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-10 as a property. A governed write can be reconstructed from the Record alone only if the Record holds the whole event set of REQ-AUD-002 for it.
// Whatever subset of that set is left out, and whatever extra events are mixed in, the check names exactly the missing events, and it passes only when none is missing. Data is SYNTHETIC.

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/record/completeness"
)

func TestINV10ADecisionIsReconstructableOnlyFromTheWholeEventSetAndTheCheckNamesWhatIsMissing(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		var kept, want []string
		for _, ty := range full {
			if rapid.IntRange(0, 3).Draw(rt, "drop "+ty) == 0 {
				if ty == "EXPLANATION_RENDERED" {
					want = append(want, completeness.ExplanationEither)
				} else {
					want = append(want, ty)
				}
				continue
			}
			kept = append(kept, ty)
			for i, n := 0, rapid.IntRange(0, 2).Draw(rt, "repeats "+ty); i < n; i++ {
				kept = append(kept, ty)
			}
		}
		kept = append(kept, "SOMETHING_ELSE")
		rep := completeness.Check(rows("corr_1", kept...), nil)
		if !slices.Contains(kept, "DECISION_MADE") && !slices.Contains(kept, "GRANT_ISSUED") && !slices.Contains(kept, "GRANT_SPENT") && !slices.Contains(kept, "DISPATCH_ATTEMPTED") &&
			!slices.Contains(kept, "RECEIPT") && !slices.Contains(kept, "REVALIDATION_PASSED") {
			return // nothing marks the correlation as a governed write, so there is no set to require
		}
		if rep.Complete() != (len(want) == 0) {
			rt.Fatalf("kept %v: complete=%v, missing want %v", kept, rep.Complete(), want)
		}
		if len(want) > 0 {
			got := rep.Incomplete[0].Missing
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				rt.Fatalf("kept %v: missing %v, want %v", kept, got, want)
			}
		}
	})
}
