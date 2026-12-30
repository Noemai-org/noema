package reconstruct

import "testing"

// PCK-06 (A1958; REQ-AUD-003; INV-10): the review of noema#1768 (EL, finding 2). A policy item whose rule IDs are not in the form the projection serves must fail the build, never show no references
// and say nothing. SYNTHETIC data only.
func TestAPolicyItemWithRuleIDsInAnotherFormFailsTheBuildAndShowsNoSilentGap(t *testing.T) {
	const rule = "test.pol.default.permit_case_writes"
	docs := map[string]PolicyDocument{"evt_synth0001": {PolicyID: "test.pol", Version: "3.1", DocumentHash: "sha256:00", ControlRefs: map[string][]string{rule: {"CTRL-7"}}}}
	for name, ids := range map[string]any{"a list of any": []any{rule}, "a string": rule, "no list": nil} {
		it := item{secPolicy, map[string]any{"record_event_id": "evt_synth0001", "facts": map[string]any{"policy_id": "test.pol", "rule_ids": ids}}}
		out, err := withControlRefs([]item{it}, docs)
		if err == nil {
			t.Errorf("%s: no error and %d items; the references of a rule that has them were dropped without a word", name, len(out))
		}
	}
	served := item{secPolicy, map[string]any{"record_event_id": "evt_synth0001", "facts": map[string]any{"policy_id": "test.pol", "rule_ids": []string{rule}}}}
	if out, err := withControlRefs([]item{served}, docs); err != nil || len(out) != 2 {
		t.Errorf("the served form: %d items, %v; want the item and its references", len(out), err)
	}
}
