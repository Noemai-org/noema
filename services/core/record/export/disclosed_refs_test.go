package export_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// A2318 (REQ-AUD-003, INV-22): an explanation and a question that name references are exported as the entries of any other: no part of a reference leaves. SYNTHETIC data.
func TestADisclosedReferenceDoesNotLeaveInTheExport(t *testing.T) {
	w := newWorld(t)
	events := story("ALLOW")
	events[4].payload = map[string]any{"clarification_id": "clr_synth0001", "offered_refs": []any{"test.transaction:TX*8213"}}
	events[4].eventType, events[4].objectRef = "CLARIFICATION_REQUESTED", "clr_synth0001"
	for i := range events {
		if events[i].eventType == "EXPLANATION_RENDERED" {
			events[i].payload = map[string]any{"claims": []any{map[string]any{"text": "Your transfer has settled.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{"test.transaction:TX88213"}}}}
			events = events[:i+1]
			break
		}
	}
	if events[len(events)-1].eventType != "EXPLANATION_RENDERED" {
		t.Fatal("the story has no explanation")
	}
	w.append(t, tenant, "corr_ref02", events...)
	got, err := export1(t, w, tenant, "corr_ref02")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "8213") {
		t.Errorf("the export (%v) holds the reference: %s", err, raw)
	}
}
