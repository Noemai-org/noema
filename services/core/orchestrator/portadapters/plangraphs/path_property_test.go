package plangraphs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnable"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// pathState is a SYNTHETIC evidence state: one boolean for each node's precondition and each edge's condition.
type pathState struct {
	scope predicate.Scope
	env   predicate.Env
}

func (s pathState) Scope() predicate.Scope { return s.scope }
func (s pathState) Env() predicate.Env     { return s.env }

func pathRegistry(t *testing.T) (*registry.Registry, []string) {
	t.Helper()
	b, err := os.ReadFile("../../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry.Load(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, id := range r.IDs() {
		if r.Registered(id) && !r.IsProhibited(id) {
			ids = append(ids, id)
		}
	}
	return r, ids
}

// PLN-03, REQ-AG-003, the acceptance property over graphs AND states: a random graph with a random truth for every precondition and edge condition, the runnable steps of that state less the
// ones Trust did not authorize, and the plan the adapters build. Every step of every plan is a node whose own precondition and incoming conditions are true, planned after every node it
// depends on; a runnable set that Trust authorized whole is always planned, and one with a gap never is.
func TestEveryPlanOverRandomGraphsAndStatesIsAPathWithItsConditionsTrue(t *testing.T) {
	reg, caps := pathRegistry(t)
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(1, min(8, len(caps))).Draw(rt, "nodes")
		vars, types := map[string]predicate.Value{}, map[string]predicate.Type{}
		fact := func(name string) string { // three in four are true, so that long paths are common
			vars[name], types[name] = predicate.Bool(rapid.IntRange(0, 3).Draw(rt, name) > 0), predicate.Boolean
			return name + " == true"
		}
		g := plangraphs.PackGraph{IntentNode: node, GraphVersion: "1.0.0", Slots: nodeSlots}
		rg := runnable.Graph{}
		capOf := map[string]string{}
		for i := range n {
			id := fmt.Sprintf("n%d", i)
			capOf[id] = caps[i]
			step := plangraphs.PackStep{NodeID: id, CapabilityID: caps[i], Preconditions: []string{fact("pre_" + id)}}
			on := []int{}
			if i > 0 {
				on = rapid.SliceOfNDistinct(rapid.IntRange(0, i-1), 0, min(i, 2), rapid.ID).Draw(rt, "deps of "+id)
			}
			if len(on) == 0 {
				g.Roots = append(g.Roots, id)
			}
			for _, d := range on {
				g.Edges = append(g.Edges, planner.Edge{NodeID: id, DependsOn: fmt.Sprintf("n%d", d), Condition: fact(fmt.Sprintf("edge_%d_%s", d, id))})
			}
			g.Steps = append(g.Steps, step)
			rg.Nodes = append(rg.Nodes, runnable.Node{NodeID: id, Kind: "WRITE", CapabilityID: caps[i], Preconditions: step.Preconditions})
		}
		g.Steps = rapid.Permutation(g.Steps).Draw(rt, "file order")
		rg.Roots = g.Roots
		for _, e := range g.Edges {
			rg.Edges = append(rg.Edges, runnable.Edge(e))
		}
		run, err := runnable.Runnable(rg, pathState{scope: predicate.Scope{Variables: types}, env: predicate.Env{Variables: vars, Now: 1000}})
		if err != nil {
			rt.Fatalf("the state does not evaluate: %v", err)
		}
		ask := slices.DeleteFunc(slices.Clone(run), func(string) bool { return rapid.IntRange(0, 4).Draw(rt, "not authorized") == 0 })
		if len(ask) == 0 {
			return // the intake never asks for an empty set (A511)
		}
		gap := false
		for _, e := range g.Edges {
			gap = gap || slices.Contains(ask, capOf[e.NodeID]) && !slices.Contains(ask, capOf[e.DependsOn])
		}
		_, a := build(g, intent())
		a.Contexts = fakeContexts{pc: plangraphs.PlanContext{Runnable: ask}}
		var built planner.Plan
		pl := trustport.PlannerAdapter{Registry: reg, Graphs: a, Build: func(r *registry.Registry, q planner.PathRequest) (planner.Plan, error) {
			p, err := planner.NewPath(r, q)
			built = p
			return p, err
		}}
		plan, err := pl.Plan(context.Background(), req())
		if gap {
			if !errors.Is(err, intake.ErrPlanInvalid) || !errors.Is(err, planner.ErrNotAPath) || len(plan.Steps) != 0 {
				rt.Fatalf("%v of %v has a gap: plan %+v, %v; want ErrNotAPath", ask, run, plan, err)
			}
			return
		}
		if err != nil || len(plan.Steps) != len(ask) {
			rt.Fatalf("%v of %v has a path: plan %+v, %v", ask, run, plan, err)
		}
		isTrue := func(name string) bool { return vars[name] == predicate.Bool(true) }
		before := map[string]bool{}
		for _, s := range built.Document().Steps {
			id := string(s.NodeId)
			if capOf[id] != string(s.CapabilityId) || !isTrue("pre_"+id) {
				rt.Fatalf("step %q (%s) is not a node of the graph with its precondition true", id, s.CapabilityId)
			}
			reached := slices.Contains(g.Roots, id)
			for _, e := range g.Edges {
				if e.NodeID != id {
					continue
				}
				if reached = true; !before[e.DependsOn] || !isTrue("edge_"+e.DependsOn[1:]+"_"+id) {
					rt.Fatalf("step %q was reached through %+v, which was not satisfied", id, e)
				}
			}
			if !reached {
				rt.Fatalf("step %q is reached by no edge and is no root", id)
			}
			before[id] = true
		}
	})
}

// PLN-03, REQ-AG-003: a runnable capability that two nodes name does not say which node may run, so nothing is planned; a capability two nodes name that is not asked for changes nothing.
func TestARunnableCapabilityOfTwoNodesIsNotPlanned(t *testing.T) {
	g := packGraph()
	g.Steps = append(g.Steps, plangraphs.PackStep{NodeID: "route_again", CapabilityID: capRoute})
	g.Edges = append(g.Edges, planner.Edge{NodeID: "route_again", DependsOn: "route_case"})
	_, a := build(g, intent())
	out, err := a.Graph(context.Background(), req())
	var why interface{ PlanReason() string }
	if !errors.Is(err, plangraphs.ErrAmbiguousNode) || !errors.Is(err, trustport.ErrPlanGraphInvalid) || !errors.As(err, &why) || why.PlanReason() != "ambiguous_node" || len(out.Steps) != 0 {
		t.Errorf("graph %+v, %v; want ErrAmbiguousNode", out, err)
	}
	if out, err := a.GraphWith(context.Background(), req(), plangraphs.PlanContext{Runnable: []string{capCreate}}); err != nil || len(out.Steps) != 1 {
		t.Errorf("the other capability alone: %+v, %v", out, err)
	}
}
