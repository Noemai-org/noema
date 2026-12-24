package trustport_test

// PLN-03 (REQ-AG-003; A1956; SYNTHETIC): the plan the intake gets says which declared edges admitted each step. The property holds the answer to the graph over random acyclic graphs.

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestThePlanSaysWhichEdgesAdmittedItAndItsHashDoesNotChange(t *testing.T) {
	s := plannerSteps()
	g := trustport.PlanGraph{GraphID: "fin.graph.synthetic", GraphVersion: "1.0.0", Roots: []string{s[0].NodeID}, Edges: []planner.Edge{{NodeID: s[1].NodeID, DependsOn: s[0].NodeID, Condition: "x == 1"}}, Steps: s}
	p, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(true))
	if err != nil {
		t.Fatal(err)
	}
	want := &intake.PlanPath{GraphID: "fin.graph.synthetic", GraphVersion: "1.0.0", IntentNode: "dispute_transaction", Nodes: []string{s[0].NodeID, s[1].NodeID},
		Edges: []intake.PlanEdge{{Step: 1, DependsOn: s[0].NodeID, Node: s[1].NodeID}}}
	if !reflect.DeepEqual(p.Path, want) {
		t.Errorf("path %+v; want %+v", p.Path, want)
	}
	// the same steps as two roots have the same plan document, so the same hash, and no admitting edge
	g.GraphID, g.Roots, g.Edges = "", []string{s[0].NodeID, s[1].NodeID}, nil
	roots, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(true))
	if err != nil || roots.Hash != p.Hash || roots.Path == nil || len(roots.Path.Edges) != 0 {
		t.Errorf("two roots: %+v, %v; want the hash %s and no edge", roots, err, p.Hash)
	}
	// the one next step after a verified one names the edge from the step that has run (A1258)
	g.Roots, g.Edges, g.Steps = []string{s[0].NodeID}, []planner.Edge{{NodeID: s[1].NodeID, DependsOn: s[0].NodeID}}, s[1:]
	r := plannerReq(true)
	r.Continuation = true
	next, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), r)
	if err != nil || !reflect.DeepEqual(next.Path.Edges, []intake.PlanEdge{{Step: 0, DependsOn: s[0].NodeID, Node: s[1].NodeID}}) {
		t.Errorf("a continuation: %+v, %v", next.Path, err)
	}
	read, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(false))
	if err != nil || read.Path != nil {
		t.Errorf("a read: %+v, %v; want no path", read.Path, err)
	}
}

// Every plan the adapter gives is a valid path (the task's done_when): each step is a declared root with no edge, or has exactly the declared edges into its node, from steps before it.
func TestEveryPlanTheAdapterGivesNamesExactlyTheDeclaredEdgesIntoItsSteps(t *testing.T) {
	base := plannerSteps()[1]
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(rt, "nodes")
		g := trustport.PlanGraph{GraphVersion: "1.0.0"}
		declared := map[string]map[string]bool{}
		for i := 0; i < n; i++ {
			s := base
			s.NodeID = fmt.Sprintf("node_%c", 'a'+i)
			g.Steps, declared[s.NodeID] = append(g.Steps, s), map[string]bool{}
			for j := 0; j < i; j++ {
				if rapid.Bool().Draw(rt, "edge") {
					g.Edges = append(g.Edges, planner.Edge{NodeID: s.NodeID, DependsOn: g.Steps[j].NodeID})
					declared[s.NodeID][g.Steps[j].NodeID] = true
				}
			}
			if len(declared[s.NodeID]) == 0 {
				g.Roots = append(g.Roots, s.NodeID)
			}
		}
		g.Steps = rapid.Permutation(g.Steps).Draw(rt, "order")
		p, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(true))
		if err != nil {
			rt.Fatal(err)
		}
		at := map[string]int{}
		for i, id := range p.Path.Nodes {
			at[id] = i
		}
		got := map[string]map[string]bool{}
		for id := range declared {
			got[id] = map[string]bool{}
		}
		for _, e := range p.Path.Edges {
			if p.Path.Nodes[e.Step] != e.Node || at[e.DependsOn] >= e.Step || got[e.Node][e.DependsOn] {
				rt.Fatalf("edge %+v does not lead from an earlier step to its own, once: %v", e, p.Path.Nodes)
			}
			got[e.Node][e.DependsOn] = true
		}
		if len(at) != n || !reflect.DeepEqual(got, declared) {
			rt.Fatalf("admitted by %v; want the declared %v", got, declared)
		}
	})
}
