package verifier_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// A1313 (INV-04, REQ-VER-002): the case system stores the reference the bridge sends, the whole `<vertical>.<kind>:<id>`, and the request binds the same whole reference, so a case stored under it is
// found, equal in both reads, and the verdict is ACHIEVED. SYNTHETIC data.
func TestACaseStoredUnderTheWholeSubjectReferenceIsAchieved(t *testing.T) {
	const whole = "syn.thing:TX1"
	stored := theCase()
	stored.SubjectRef = whole
	w := newWorld(t, func(w *world) {
		w.req.TransactionRef = whole
		w.req.Bindings = map[string]string{"subject_resource": whole, "intent_id": intent}
		w.read.byKey = []step{complete(stored)}
		w.read.byTx = []step{complete(stored)}
	})
	res, _ := w.decided(t)
	want(t, res, verifier.Achieved, verifier.ReasonPredicateTrue)
}
