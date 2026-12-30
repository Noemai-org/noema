package main

import (
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
)

// INP-01 (PUS-08, EC-C01; INV-14; the review of noema#1789, EL): a person's choice settles the contradiction flag only for an intent whose pack lists it. A pack that does not list the flag settles
// none, so the question is asked again and never skipped. SYNTHETIC packs.
func TestAChoiceSettlesTheContradictionFlagOnlyForAPackThatListsIt(t *testing.T) {
	bound := func(node, pack string) tenantPack {
		req, err := interpreterport.RequiredFromPack([]byte(`{"intent_nodes":[{"node_id":"` + node + `","slots":[]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return tenantPack{Parts: packParts{Ref: node, Pack: []byte(pack), Required: req}}
	}
	reg := newPackRegistry(bound("node.legacy", `{}`).Parts)
	reg.tenants["ten_a"] = map[string]tenantPack{
		"a": bound("node.a", `{"understanding":{"material_flags":["CONTRADICTS_PRIOR_TURN"]}}`),
		"b": bound("node.b", `{"understanding":{"state_flags":{"AMBIGUOUS":"MANY_B"}}}`),
		"c": bound("node.c", `{}`), "d": bound("node.d", `{`)}
	of := settledByChoice(reg)
	for _, c := range []struct {
		tenant, node string
		want         []string
	}{
		{"ten_a", "node.a", []string{"CONTRADICTS_PRIOR_TURN"}}, // the pack lists it
		{"ten_a", "node.b", []string{"MANY_B"}},                 // it does not: only its own state flag
		{"ten_a", "node.c", nil}, {"ten_a", "node.d", nil}, {"ten_a", "node.x", nil}, {"ten_b", "node.a", nil},
	} {
		got := of(c.tenant, c.node)
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s %s: %v; want %v", c.tenant, c.node, got, c.want)
		}
	}
}
