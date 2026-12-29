package main

import (
	"encoding/json"
	"os"
	"testing"
)

// TRU-15 (A1774; REQ-TRU-009, AGENT-16): the bound the composition hands to the approval-evidence loader is the maximum its own schema states, so the two cannot drift apart. SYNTHETIC fixture-free test.
func TestTheApprovalAgeBoundIsTheSchemasMaximum(t *testing.T) {
	raw, err := os.ReadFile("../../../../packs/schemas/approval_evidence.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties struct {
			MaxAge struct {
				Maximum int64 `json:"maximum"`
			} `json:"max_age_seconds"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if s.Properties.MaxAge.Maximum != approvalAgeSchemaMaxSeconds {
		t.Fatalf("the schema's maximum is %d, the composition's bound is %d", s.Properties.MaxAge.Maximum, approvalAgeSchemaMaxSeconds)
	}
}
