package reconstruct_test

import (
	"reflect"
	"testing"
)

// REC-14 slice 2 (a) (A1752; REQ-AUD-001, REQ-AUD-003; INV-09, INV-10): the events Trust writes for a decision that applied rules of two policy versions, appended to a real Record and read back
// from it alone. The committed body is validated against the reconstruction contract by tools/contracts/test_reconstruction_golden.py. SYNTHETIC data only.
func TestTheTwoPolicyVersionsOfADecisionReconstructFromTheRecordAlone(t *testing.T) {
	const dec = "dec_synth0008"
	w := newWorld(t)
	st := w.append(t, tenant, "corr_policy",
		ev{writtenBy: "core-trust", eventType: "STATE_RECONCILED", objectRef: "rec_synth0008", payload: map[string]any{"classification": "SUCCESS_CONFIRMED", "fact_status": "KNOWN"}},
		ev{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: dec, payload: map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.1",
			"rule_ids": []any{"test.pol.default.permit_case_writes", "test.pol.workflow.case_dedupe"}}},
		ev{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: dec, payload: map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.2",
			"rule_ids": []any{"test.pol.default.confirm_case_writes"}, "reason_codes": []any{"test.reason.confirm_first"}}},
		ev{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: dec, payload: map[string]any{"decision_outcome": "CONFIRM", "decision_id": dec}})
	raw, err := build(t, w, tenant, "corr_policy")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	got := b.section("POLICY")
	want := []map[string]any{
		{"policy_id": "test.pol", "policy_version": "test.pol@3.1", "rule_ids": []any{"test.pol.default.permit_case_writes", "test.pol.workflow.case_dedupe"}},
		{"policy_id": "test.pol", "policy_version": "test.pol@3.2", "rule_ids": []any{"test.pol.default.confirm_case_writes"}, "reason_codes": []any{"test.reason.confirm_first"}},
	}
	if len(got) != len(want) {
		t.Fatalf("POLICY %+v, want one item for each policy version", got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i].Facts, want[i]) || got[i].RecordEventID != st[i+1].EventID {
			t.Errorf("POLICY item %d: %v citing %s, want %v citing %s", i, got[i].Facts, got[i].RecordEventID, want[i], st[i+1].EventID)
		}
	}
	golden(t, "policy_versions", raw)
}
