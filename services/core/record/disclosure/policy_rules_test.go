package disclosure_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/disclosure"
)

// REC-14, REC-15 (A1025, A1752, A1753, A1754; OD-P-257 open): the rules a decision applied are shown by the reconstruction only. A disclosure carries the event's place in the chain and its hash, and
// nothing of its payload: no rule ID, no policy version and no control reference.
func TestADisclosureCarriesNothingOfAPolicyEvaluatedPayload(t *testing.T) {
	b, _, _ := signedChain(t, []spec{{"POLICY_EVALUATED", map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.1",
		"rule_ids": []any{"test.pol.default.permit_case_writes"}, "reason_codes": []any{"test.reason.permitted"}, "control_refs": []any{"CTRL-7"}}}, {"POLICY_NO_RULE_MATCHED", map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.2"}}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range doc.Events {
		if string(e.Payload) != "null" || !e.Redacted || e.PayloadHash != b.Events[i].PayloadHash {
			t.Fatalf("payload %s redacted %v, want null, redacted, with its original hash", e.Payload, e.Redacted)
		}
	}
	for _, s := range []string{"rule_ids", "test.pol", "test.reason", "control_refs", "CTRL-7"} {
		if strings.Contains(string(marshal(t, doc)), s) {
			t.Errorf("%q is in the disclosure", s)
		}
	}
}
