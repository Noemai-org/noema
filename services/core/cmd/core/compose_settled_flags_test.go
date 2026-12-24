package main

import (
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
)

// A1969: the flags a choice settles are the ones the intent's own pack states, and an intent or a pack that states none settles none.
func TestAMB03TheSettledFlagsAreTheIntentsOwnPacks(t *testing.T) {
	bound := func(node, pack string) tenantPack {
		req, err := interpreterport.RequiredFromPack([]byte(`{"intent_nodes":[{"node_id":"` + node + `","slots":[]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return tenantPack{Parts: packParts{Ref: node, Pack: []byte(pack), Required: req}}
	}
	reg := newPackRegistry(bound("node.legacy", `{}`).Parts)
	reg.tenants["ten_a"] = map[string]tenantPack{
		"a": bound("node.a", `{"understanding":{"state_flags":{"AMBIGUOUS":"MANY_A","NO_CANDIDATES":"NONE_A"},"material_flags":["MANY_A","OTHER_A"]}}`),
		"b": bound("node.b", `{"understanding":{"state_flags":{"AMBIGUOUS":"MANY_B"}}}`), "c": bound("node.c", `{}`), "d": bound("node.d", `{`)}
	of := settledFlags(reg)
	for _, c := range []struct {
		tenant, node string
		want         []string
	}{{"ten_a", "node.a", []string{"MANY_A", "NONE_A"}}, {"ten_a", "node.b", []string{"MANY_B"}}, {"ten_a", "node.c", nil}, {"ten_a", "node.d", nil}, {"ten_a", "node.x", nil}, {"ten_b", "node.a", nil}} {
		got := of(c.tenant, c.node)
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s %s: %v; want %v", c.tenant, c.node, got, c.want)
		}
	}
}
