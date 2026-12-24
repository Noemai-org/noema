package verifier_test

// EXE-18 (A2036; REQ-VER-001; INV-04, INV-19; SYNTHETIC): a status outside the pack's vocabulary is never an achieved effect and never "nothing was written": the verdict is UNKNOWN, so nothing is
// written again. This is what the verifier already does; the test holds it for the words a target may now pass through.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestAStatusOutsideThePacksWordsIsUnknownNeverAbsent(t *testing.T) {
	for _, status := range []string{"In progress", "", " ", "open", "Open", "OPEN ", "closed"} {
		c := theCase()
		c.Status = status
		w := newWorld(t, func(w *world) { w.read.byKey, w.read.byTx = []step{complete(c)}, []step{complete(c)} })
		res, wr := w.decided(t)
		want(t, res, verifier.Unknown, verifier.ReasonInconsistent)
		if wr.RecoveryRequestID == "" {
			t.Errorf("%q: UNKNOWN without a recovery request", status)
		}
	}
}
