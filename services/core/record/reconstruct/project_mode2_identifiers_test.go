package reconstruct

// The item's own keys are held to the six identifiers by TestTheRequestOfAProposalServesItsIdentifiersAndNothingElse (project_mode2_test.go); this test adds what is new: another
// principal's data stored in the payload is never served in the body, with or without the payloads view.
//
// BEN-39 P11 (Codex's question on noema#1594; REQ-AUD-001, REQ-AUD-003, REQ-UI-001, INV-02, INV-12, AGENT-13): the REQUEST of a Mode 2 reconstruction is served by identifiers
// only. Whatever else a stored PROPOSAL_RECEIVED payload carries, and whoever it names, the served body holds none of it: not another principal's identifier, not a target
// the proposal named, not parameters or a token, not a member the contract does not list. SYNTHETIC data only (AGENT-25).

import (
	"strings"
	"testing"
)

func TestTheRequestIsServedByIdentifiersOnlyAndCarriesNoOtherPrincipalsData(t *testing.T) {
	received := m2Received()
	hostile := map[string]string{
		"principal_id": "usr_OTHERPRINCIPAL99", "customer_name": "Synthetic Other Person", "params": "SYNTHETIC-PARAMS-IN-CLEAR", "bearer": "SYNTHETIC-BEARER-VALUE",
		"account_number": "SYNTHETIC4111111111111111",
	}
	for k, v := range hostile {
		received[k] = v
	}
	story := m2Story()
	story[0].payload = received
	for _, payloads := range []bool{false, true} {
		res := served(t, m2Chain(t, story), m2Tenant, m2Corr, Options{Payloads: payloads})
		body := string(res.Body)
		for k, v := range hostile {
			if strings.Contains(body, v) {
				t.Errorf("payloads=%v: the served body holds %s (%q) of another principal or of the request", payloads, k, v)
			}
		}
		if !payloads && strings.Contains(body, "synth.item:ITEM001") {
			t.Errorf("the request section names the target %q: identifiers only (agent, key, delegation, proposal, request, capability)", "synth.item:ITEM001")
		}
	}
}
