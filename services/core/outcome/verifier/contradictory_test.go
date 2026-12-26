package verifier_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// REC-14 (c) (REQ-AUD-001, REQ-VER-001; INV-04, INV-07, INV-19): when Outcome's own two reads contradict each other the verdict is never ACHIEVED, whatever the receipt claims: it is UNKNOWN, with no
// true predicate and with a recovery request. Each read alone would satisfy the predicate or prove the absence, so only the contradiction stands in the way. SYNTHETIC.
func TestContradictoryReadsNeverReachAchieved(t *testing.T) {
	changed := func(f func(*verifier.TargetRecord)) step { c := theCase(); f(&c); return complete(c) }
	for name, reads := range map[string]struct{ key, subject step }{
		"there by key, absent by subject":  {complete(theCase()), complete()},
		"absent by key, there by subject":  {complete(), complete(theCase())},
		"two versions of the same record":  {complete(theCase()), changed(func(c *verifier.TargetRecord) { c.Epoch++ })},
		"two statuses of the same record":  {complete(theCase()), changed(func(c *verifier.TargetRecord) { c.Status = "CLOSED" })},
		"two records hold the same key":    {complete(theCase()), changed(func(c *verifier.TargetRecord) { c.ID = "other_2" })},
		"the reads name different tenants": {complete(theCase()), changed(func(c *verifier.TargetRecord) { c.TenantID = "ten_bb" })},
	} {
		for _, state := range []string{"ACKNOWLEDGED", "OUTCOME_UNKNOWN", "DISPATCHED", "REJECTED_BY_TARGET"} {
			t.Run(name+", receipt "+state, func(t *testing.T) {
				w := newWorld(t, func(w *world) {
					w.store.receipt.State = state
					w.read.byKey, w.read.byTx = []step{reads.key}, []step{reads.subject}
				})
				res, wr := w.decided(t)
				want(t, res, verifier.Unknown, verifier.ReasonInconsistent)
				if wr.RecoveryRequestID == "" || (wr.Verdict.PredicateResult != nil && *wr.Verdict.PredicateResult) {
					t.Fatalf("recovery %q, predicate %v; want a recovery request and no true predicate", wr.RecoveryRequestID, wr.Verdict.PredicateResult)
				}
			})
		}
	}
}
