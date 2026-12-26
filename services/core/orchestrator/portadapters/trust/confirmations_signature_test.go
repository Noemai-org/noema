package trustport_test

// SEC-21-1b (A2276; REQ-SEC-005, REQ-TRU-009, REQ-TRU-017; INV-03, INV-25; SoT §47.4, F-5): the grant path checks the request's signature again. An ACCEPT of a request whose signature did not
// verify (none, another body's, a key Trust does not hold; the store says so in StoredRequest.Signed) is never Given: it is Refused, with no reason (the binding mismatch of A897), so the Recorder
// closes the decision as a REJECT and records CONFIRMATION_REFUSED. A request whose signature verified is judged as before. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestAnAcceptOfARequestWhoseSignatureDidNotVerifyIsRefusedNeverGiven(t *testing.T) {
	for _, requirement := range []string{"SELF", "MAKER_CHECKER"} {
		req := cpAnswered(requirement, cpAccept("prn_1"))
		if requirement == "MAKER_CHECKER" {
			req = cpAnswered(requirement, cpAccept("prn_2", "approver"))
		}
		req.Signed = false
		w := cpBuild(t, requirement, &cpStore{req: req, found: true})
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if err != nil || got != (intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: "cfr_1"}) {
			t.Errorf("%s, unsigned: %+v %v, want Refused for cfr_1 with no reason", requirement, got, err)
		}
		req.Signed = true
		w = cpBuild(t, requirement, &cpStore{req: req, found: true})
		if got, err = w.path.Status(cpCtx(t), cpAdmitted(), cpFresh()); err != nil || got.Status != intake.ConfirmationGiven {
			t.Errorf("%s, signed: %+v %v, want Given", requirement, got, err)
		}
	}
}
