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
				writes := map[string]bool{}
				for _, gn := range g.Nodes {
					if gn.Kind == "WRITE" {
						writes[gn.Capability] = true
					}
				}
				for _, gn := range g.Nodes {
					if gn.ID == g.Roots[0] && gn.Kind == "WRITE" && len(writes) == 1 { // A1394: the one write of the graph, and it roots the graph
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

// A1394: a node owns a write only when its action graph has exactly one WRITE step and that step roots the graph. Zero writes, or two, give none, so the intent asks for nothing and is refused
// downstream; the pack is read as data and no capability id is written here. The node and its graph are found in the real pack, then the graph file is changed.
func ownedNodeAndGraph(t *testing.T) (node, graphFile string, p *trustpack.Pack) {
	t.Helper()
	p = loadReal(t)
	var doc struct {
		Nodes []struct {
			ID          string `json:"node_id"`
			ActionGraph string `json:"action_graph"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(readPackFile(t, packFileName), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		if n.ActionGraph == "" || p.OwnCapability(n.ID) == "" {
			continue
		}
		for _, rel := range readRawPack(t).Graphs {
			var g rawGraph
			if err := json.Unmarshal(readPackFile(t, rel), &g); err != nil {
				t.Fatal(err)
			}
			if g.ID == n.ActionGraph {
				return n.ID, rel, p
			}
		}
	}
	t.Fatal("no node of the real pack owns a write")
	return "", "", nil
}

func TestAGraphWithNoWriteStepIsOwnedByNoOne(t *testing.T) {
	node, rel, _ := ownedNodeAndGraph(t)
	m := files(t)
	m[rel] = edit(t, m[rel], func(g map[string]any) {
		for _, n := range g["nodes"].([]any) {
			n.(map[string]any)["kind"] = "READ"
		}
	})
	p, err := loadFiles(t, m)
	if err != nil {
		t.Skipf("a graph with no write does not load, so the pack refuses it before ownership is asked: %v", err)
	}
	if got := p.OwnCapability(node); got != "" {
		t.Errorf("a graph with no write step is owned by %q", got)
	}
}

func TestAGraphWithTwoWriteStepsIsOwnedByNoOne(t *testing.T) {
	node, rel, real := ownedNodeAndGraph(t)
	var other string
	for _, n := range readRawPack(t).Nodes {
		if c := real.OwnCapability(n.ID); c != "" && c != real.OwnCapability(node) {
			other = c
			break
		}
	}
	if other == "" {
		t.Fatal("the real pack has no second write capability: the check proved nothing")
	}
	m := files(t)
	m[rel] = edit(t, m[rel], func(g map[string]any) {
		nodes := g["nodes"].([]any)
		second := map[string]any{}
		for k, v := range nodes[0].(map[string]any) {
			second[k] = v
		}
		second["node_id"] = "second_write"
		second["capability_id"] = other
		g["nodes"] = append(nodes, second)
		g["edges"] = append(g["edges"].([]any), map[string]any{"node_id": "second_write", "depends_on": nodes[0].(map[string]any)["node_id"], "condition": nil})
	})
	p, err := loadFiles(t, m)
	if err != nil {
		t.Fatalf("the changed pack does not load: %v", err)
	}
	if got := p.OwnCapability(node); got != "" {
		t.Errorf("a graph with two write steps is owned by %q", got)
	}
}

func TestAGraphWithOneWriteStepStillOwnsIt(t *testing.T) {
	node, _, real := ownedNodeAndGraph(t)
	if real.OwnCapability(node) == "" {
		t.Fatal("the unchanged graph owns no write")
	}
}
