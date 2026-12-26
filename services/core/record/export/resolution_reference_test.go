package export_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// A2159 (OD-P-314; REQ-AUD-003, INV-22): a resolution that names a reference of five digits is exported as the entry of any other: no part of the reference leaves. SYNTHETIC data.
func TestAResolvedReferenceDoesNotLeaveInTheExport(t *testing.T) {
	w := newWorld(t)
	events := story("ALLOW")
	events[4].payload = map[string]any{"candidate_count": 1, "resolved_target": "test.transaction:TX88213", "resolved_candidate_id": "TX88213", "candidates": []any{map[string]any{"candidate_id": "TX88213"}}}
	w.append(t, tenant, "corr_ref01", events...)
	got, err := export1(t, w, tenant, "corr_ref01")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "8213") {
		t.Errorf("the export (%v) holds the reference: %s", err, raw)
	}
}
