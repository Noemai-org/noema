package verifier_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-38 as a property over the real verifier. The write response is never evidence of the outcome: with the receipt acknowledged or not, the verdict is ACHIEVED
// exactly when the evidence layer's own reads show the effect under the write's key, and an acknowledged receipt over reads that show nothing, something else or nothing readable never gives it. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestINV38TheWriteResponseIsNeverEvidenceOfTheOutcome(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		other := theCase()
		other.Status = "CLOSED" // a case under the key, but not the one the success predicate describes
		var reads step
		shows := false
		switch rapid.IntRange(0, 3).Draw(rt, "what the target shows") {
		case 0:
			reads, shows = complete(theCase()), true
		case 1:
			reads = complete(other)
		case 2:
			reads = complete()
		default:
			reads = down()
		}
		state := rapid.SampledFrom([]string{"ACKNOWLEDGED", "OUTCOME_UNKNOWN"}).Draw(rt, "receipt state")
		w := newWorld(t, func(w *world) {
			w.store.receipt.State = state
			w.read.byKey, w.read.byTx = []step{reads}, []step{reads}
		})
		res, _ := w.decided(t)
		if (res.Verdict == verifier.Achieved) != shows {
			rt.Fatalf("receipt %s, target shows the effect=%v: verdict %s", state, shows, res.Verdict)
		}
	})
}
