package verifier_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-15 as a property. Whatever the target says, whether the case can be read, whether the receipt is authentic and whether the case can be
// found by key, a stored verdict that is not ACHIEVED carries a Recovery Request back to Trust, and an ACHIEVED one carries none. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestINV15EveryVerdictThatIsNotAchievedReturnsToTrustWithARecoveryRequest(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		closed := theCase()
		closed.Status = "CLOSED"
		other := theCase()
		other.ID = "case_2"
		pick := func(name string) step {
			switch rapid.IntRange(0, 4).Draw(rt, name) {
			case 0:
				return complete(theCase())
			case 1:
				return complete(closed)
			case 2:
				return down()
			case 3:
				return complete()
			default:
				return complete(theCase(), other)
			}
		}
		byKey, byTx := pick("by key"), pick("by transaction")
		queryable := rapid.Bool().Draw(rt, "queryable by key")
		auth := rapid.SampledFrom([]verifier.Authenticity{verifier.AuthValid, verifier.AuthValid, verifier.AuthInvalid}).Draw(rt, "authenticity")
		w := newWorld(t, func(w *world) {
			w.read.byKey, w.read.byTx = []step{byKey}, []step{byTx}
			w.req.QueryableByKey = queryable
			w.auth.result = auth
		})
		res, wr := w.decided(t)
		if (res.Verdict == verifier.Achieved) != (wr.RecoveryRequestID == "") {
			rt.Fatalf("verdict %s with recovery request %q", res.Verdict, wr.RecoveryRequestID)
		}
	})
}
