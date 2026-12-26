package export_test

import (
	"strings"
	"testing"
)

// REC-14, REC-09 (A1752, A1754; INV-22; OD-P-257 open): the neutral export shows a policy evaluation as a DECIDE step and its digests, and nothing of its payload: no rule ID, no policy version and
// no control reference leaves in it.
func TestTheExportCarriesNothingOfAPolicyEvaluatedPayload(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_policy", ev{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: "dec_synth0008", payload: map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.1",
		"rule_ids": []any{"test.pol.default.permit_case_writes"}, "reason_codes": []any{"test.reason.permitted"}, "control_refs": []any{"CTRL-7"}}})
	got, err := export1(t, w, tenant, "corr_policy")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Step != "DECIDE" || got.Entries[0].Decision != nil || got.Entries[0].Outcome != nil {
		t.Fatalf("entries %+v, want one DECIDE step with no label", got.Entries)
	}
	raw, err := got.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"rule_ids", "test.pol", "test.reason", "control_refs", "CTRL-7"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("%q is in the export", s)
		}
	}
}
