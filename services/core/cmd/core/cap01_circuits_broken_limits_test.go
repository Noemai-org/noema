package main

// CAP-01 (REQ-CAP-003; INV-11; AGENT-16, AGENTS section 7 "no silent failures"; EL's finding 3 on noema#1548): a pack's execution-limits file that is broken must not turn the circuits
// off. A limits file of another kind is still skipped. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/limits"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// brokenLimitsPack is the real pack with its execution-limits file changed by edit; the other limits files stay as they are.
func brokenLimitsPack(t *testing.T, edit func(doc map[string]any) []byte) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	out := map[string][]byte{}
	changed := false
	for path, raw := range v.Limits {
		if _, err := limits.Load(bytes.NewReader(raw)); err == nil {
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			raw = edit(doc)
			changed = true
		}
		out[path] = raw
	}
	if !changed {
		t.Fatal("the pack has no execution-limits file")
	}
	p, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, out)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A malformed execution-limits file (its breaker out of range, or no longer a JSON document) is an error, never "no circuits".
func TestCAP01ABrokenExecutionLimitsFileIsRefusedNotSkipped(t *testing.T) {
	outOfRange := brokenLimitsPack(t, func(doc map[string]any) []byte {
		doc["circuit_breaker"].(map[string]any)["min_samples"] = 0
		raw, _ := json.Marshal(doc)
		return raw
	})
	if l, err := circuitLimitsOf([]*trustpack.Pack{outOfRange}); l != nil || !errors.Is(err, errCircuitLimits) {
		t.Errorf("out-of-range breaker: %v, %v; want the refusal errCircuitLimits", l, err)
	}
	notJSON := brokenLimitsPack(t, func(map[string]any) []byte { return []byte(`{"circuit_breaker":`) })
	if l, err := circuitLimitsOf([]*trustpack.Pack{notJSON}); l != nil || !errors.Is(err, errCircuitLimits) {
		t.Errorf("truncated file: %v, %v; want the refusal errCircuitLimits", l, err)
	}
}

// A limits file of another kind (it has neither a breaker nor a dispatch budget) is not an execution-limits file and is skipped, as before.
func TestCAP01ALimitsFileOfAnotherKindIsStillSkipped(t *testing.T) {
	if l, err := circuitLimitsOf([]*trustpack.Pack{capPack(t)}); err != nil || l == nil {
		t.Fatalf("the real pack: %v, %v; want its circuit limits with its other limits files skipped", l, err)
	}
}
