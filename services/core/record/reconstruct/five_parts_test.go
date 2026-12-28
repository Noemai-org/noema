package reconstruct_test

import (
	"strings"
	"testing"
)

// REC-14 (REQ-AUD-001, REQ-AUD-003; INV-04, INV-10): one reconstruction, built from the Record alone, shows the state before the action, the evidence snapshot, the policy rule, the action and the state
// after it together, each citing its own event. The fifth part, the delegation, has no producer yet (Mode 2), and the body must not make one up. The verdict is UNKNOWN, and nothing in the body
// reads as success. SYNTHETIC data only.
func TestOneReconstructionShowsTheStatesTheSnapshotAndTheRuleTogetherAndAnUnknownVerdictStaysUnknown(t *testing.T) {
	const dec, snap = "dec_synth0014", "evs_synth0014"
	hash := "sha256:" + strings.Repeat("ab", 32)
	w := newWorld(t)
	st := w.append(t, tenant, "corr_parts",
		ev{writtenBy: "core-evidence", eventType: "CONTEXT_SNAPSHOT_SEALED", objectRef: snap, payload: map[string]any{"snapshot_id": snap, "evidence_set_hash": hash}},
		ev{writtenBy: "core-trust", eventType: "STATE_RECONCILED", objectRef: "rec_synth0014", payload: map[string]any{"classification": "EXECUTION_OUTCOME_UNKNOWN", "fact_status": "KNOWN"}},
		ev{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: dec, payload: map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@3.1", "rule_ids": []any{"test.pol.default.permit_case_writes"}}},
		ev{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: dec, payload: map[string]any{"decision_outcome": "ALLOW", "decision_id": dec}},
		ev{writtenBy: "core-trust", eventType: "GRANT_ISSUED", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "capability_id": capability, "expires_at": "2026-11-02T10:00:00Z"}},
		ev{writtenBy: "core-execution", eventType: "GRANT_SPENT", objectRef: grantID, payload: map[string]any{"grant_id": grantID, "attempt": 1}},
		ev{writtenBy: "core-execution", eventType: "DISPATCH_ATTEMPTED", objectRef: grantID, payload: map[string]any{"attempt": 1, "capability": capability}},
		ev{writtenBy: "core-execution", eventType: "RECEIPT", objectRef: grantID, payload: map[string]any{"receipt_id": "rcp_synth0014", "grant_id": grantID, "attempt": 1, "execution_state": "OUTCOME_UNKNOWN"}},
		ev{writtenBy: "core-outcome", eventType: "VERIFICATION_READ", objectRef: "ver_synth0014", payload: map[string]any{"capability_id": capability, "fact_status": "UNKNOWN", "source": "mock-case"}},
		ev{writtenBy: "core-outcome", eventType: "VERDICT", objectRef: "ver_synth0014", payload: map[string]any{"capability_id": capability, "verdict": "UNKNOWN", "verdict_id": "ver_synth0014"}})
	raw, err := build(t, w, tenant, "corr_parts")
	if err != nil {
		t.Fatal(err)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	for _, want := range []struct {
		part, section, fact string
		value               any
		event               int
	}{
		{"the evidence snapshot", "OBSERVED_STATE", "snapshot_id", snap, 0},
		{"the state before", "OBSERVED_STATE", "classification", "EXECUTION_OUTCOME_UNKNOWN", 1},
		{"the action", "ACTION", "execution_state", "OUTCOME_UNKNOWN", 7},
		{"the state after", "DOWNSTREAM_RESULT", "fact_status", "UNKNOWN", 8},
		{"the verdict", "VERIFICATION", "verdict", "UNKNOWN", 9},
	} {
		found := false
		for _, it := range b.section(want.section) {
			found = found || (it.Facts[want.fact] == want.value && it.RecordEventID == st[want.event].EventID)
		}
		if !found {
			t.Errorf("%s is not shown in %s as %s %v citing event %d", want.part, want.section, want.fact, want.value, want.event)
		}
	}
	rule := b.section("POLICY")
	if len(rule) != 1 || rule[0].Facts["policy_version"] != "test.pol@3.1" || len(rule[0].Facts["rule_ids"].([]any)) != 1 {
		t.Errorf("POLICY %+v; want the one rule of 3.1", rule)
	}
	for _, claim := range []string{"ACHIEVED", "SUCCESS", "deleg"} {
		if strings.Contains(string(raw), claim) {
			t.Errorf("the body holds %q; the verdict is UNKNOWN and no delegation was recorded", claim)
		}
	}
}
