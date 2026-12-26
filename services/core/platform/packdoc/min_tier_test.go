package packdoc_test

// EXE-16 (A1071, A1890, OD-P-341; REQ-EXE-010, REQ-EXE-011; INV-16, INV-34): the core refuses at load a pack whose minimum connector tier would mean two things or nothing. SYNTHETIC: each case is
// the neutral fixture with one change made in memory.

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func minimumTierPack(t *testing.T, change func(doc)) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/pack.v3/synthetic_minimum_tier.json")
	if err != nil {
		t.Fatal(err)
	}
	var d doc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	change(d)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func withMinimum(d doc, id string) {
	c := capOf(d, id)
	b := doc{"connector_ref": "syn_target", "command": "syn.command", "param_map": doc{}}
	if old, ok := c["adapter_binding"].(doc); ok {
		b = old
	}
	b["min_connector_tier"] = "B"
	c["adapter_binding"] = b
}

func TestAPackWithAMinimumTierLoadsAndKeepsIt(t *testing.T) {
	b, err := packdoc.AdapterBindings(minimumTierPack(t, func(doc) {}))
	if err != nil {
		t.Fatal(err)
	}
	if got := b[evidenceCap].MinConnectorTier; got == nil || *got != "B" {
		t.Errorf("the minimum read back is %v; want B", got)
	}
}

func TestAnUnsoundMinimumTierNeverLoads(t *testing.T) {
	for name, change := range map[string]func(doc){
		"in a 3.0 pack":           func(d doc) { d["schema_version"] = "3.0"; delete(d, "handoff"); delete(d, "archetype_bindings") },
		"in a 3.1 pack":           func(d doc) { d["schema_version"] = "3.1" },
		"beside a governed write": func(d doc) { withMinimum(d, correctCap) },
		"on the delivery":         func(d doc) { withMinimum(d, deliverCap) }, // A1890: a handoff is not governed by tiers
		"a financial consequence": func(d doc) {
			delete(d, "handoff")
			capOf(d, evidenceCap)["consequence_profile"].(doc)["financial"] = "LOW"
		},
		"an access consequence": func(d doc) {
			delete(d, "handoff")
			capOf(d, evidenceCap)["consequence_profile"].(doc)["access"] = "HIGH"
		},
		"a consequence left out": func(d doc) { delete(d, "handoff"); delete(capOf(d, evidenceCap), "consequence_profile") },
		"a tier nobody knows":    func(d doc) { capOf(d, evidenceCap)["adapter_binding"].(doc)["min_connector_tier"] = "D" },
	} {
		if _, _, err := packdoc.DecodeGoverned(minimumTierPack(t, change)); !errors.Is(err, packdoc.ErrDecode) {
			t.Errorf("%s: %v; want a refusal", name, err)
		}
	}
}
