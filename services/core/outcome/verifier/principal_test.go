package verifier_test

// A1319 (REQ-VER-001, REQ-VER-002; INV-04, INV-12, AGENT-21): a record under our key that belongs to another principal is never our effect. The reads contradict the receipt, so the verdict is
// UNKNOWN with INCONSISTENT_EVIDENCE, never ACHIEVED, whichever read carries the other principal's record. SYNTHETIC data only.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestARecordUnderOurKeyOfAnotherPrincipalIsInconsistentEvidence(t *testing.T) {
	another := func(c *verifier.TargetRecord) { c.PrincipalID = "usr_999" }
	cases := map[string]struct{ key, tx []step }{
		"the key read holds it":          {key: []step{complete(withRecord(theCase(), another))}, tx: []step{complete(theCase())}},
		"the subject read holds it":      {key: []step{complete(theCase())}, tx: []step{complete(withRecord(theCase(), another))}},
		"both reads hold it":             {key: []step{complete(withRecord(theCase(), another))}, tx: []step{complete(withRecord(theCase(), another))}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, func(w *world) { w.read = &reader{byKey: c.key, byTx: c.tx} })
			res, _ := w.decided(t)
			if res.Verdict != verifier.Unknown || res.Reason != verifier.ReasonInconsistent {
				t.Fatalf("a record of another principal under our key: %+v, want UNKNOWN / INCONSISTENT_EVIDENCE", res)
			}
		})
	}
}

func withRecord(r verifier.TargetRecord, change func(*verifier.TargetRecord)) verifier.TargetRecord {
	change(&r)
	return r
}
