package trustpack_test

// GW1 (A1390; REQ-TRU-004, REQ-CAP-002; INV-14, INV-17): an intent node that is a write and names no capability slot is the request of the one write that roots its own action graph. The answer is read
// from the pack's data, by node, with no id in the code; the expectation here is read from the real pack's files by code that does not use the package under test. SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

func TestAWriteNodeOwnsTheOneWriteThatRootsItsOwnGraph(t *testing.T) {
	var raw struct {
		Nodes []struct {
			ID          string  `json:"node_id"`
			ActionGraph *string `json:"action_graph"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(readPackFile(t, packFileName), &raw); err != nil {
		t.Fatal(err)
	}
	graphs := map[string]rawGraph{}
	for _, g := range readRawGraphs(t) {
		graphs[g.ID] = g
	}
	p := loadReal(t)
	owning := 0
	for _, n := range raw.Nodes {
		want := ""
		if n.ActionGraph != nil {
			if g, ok := graphs[*n.ActionGraph]; ok && len(g.Roots) == 1 {
				for _, gn := range g.Nodes {
					if gn.ID == g.Roots[0] && gn.Kind == "WRITE" {
						want = gn.Capability
					}
				}
			}
		}
		if want != "" {
			owning++
		}
		if got := p.OwnCapability(n.ID); got != want {
			t.Errorf("OwnCapability(%q) = %q; want %q", n.ID, got, want)
		}
	}
	if owning == 0 {
		t.Fatal("no node of the real pack owns a write: the check proved nothing")
	}
	if got := p.OwnCapability("no.such.node"); got != "" {
		t.Errorf("an unknown node owns %q", got)
	}
}

func TestANilPackOwnsNothing(t *testing.T) {
	var p *trustpack.Pack
	if got := p.OwnCapability("any.node"); got != "" {
		t.Errorf("a nil pack owns %q", got)
	}
}
