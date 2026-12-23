package planner_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	"github.com/Noemai-org/noema/services/core/execution/registry"
)

// PLN-03: a plan is a path of the pack's action graph (REQ-AG-003; INV-18). SYNTHETIC graphs and nodes.

func spec(ids ...string) []planner.StepSpec {
	out := make([]planner.StepSpec, len(ids))
	for i, id := range ids {
		out[i] = planner.StepSpec{NodeID: id, CapabilityID: "fin.cap.lookup_transaction", Params: map[string]any{"node": id}}
	}
	return out
}

func edge(node, on string) planner.Edge { return planner.Edge{NodeID: node, DependsOn: on} }

func nodesOf(p planner.Plan) []string {
	var out []string
	for _, s := range p.Document().Steps {
		out = append(out, string(s.NodeId))
	}
	return out
}

// chain is the graph a -> b -> c, with a condition on its last edge, and the named steps.
func chain(steps ...string) planner.PathRequest {
	return planner.PathRequest{GraphVersion: "1.0.0", IntentNode: "sim.node", Roots: []string{"a"}, Edges: []planner.Edge{edge("b", "a"), {NodeID: "c", DependsOn: "b", Condition: "sim.x == true"}}, Steps: spec(steps...)}
}

// The path is planned whatever order the steps come in; the plan and its hash are the ones New gives for the ordered steps, so the admissions are outside plan.v1.
func TestAPathIsPlannedInTheGraphsOrderAndSaysWhatAdmittedEachStep(t *testing.T) {
	r := reg(t)
	want, err := planner.New(r, "1.0.0", "sim.node", spec("a", "b", "c"))
	if err != nil {
		t.Fatal(err)
	}
	wantHash, _ := want.Hash()
	for _, given := range [][]string{{"a", "b", "c"}, {"c", "b", "a"}, {"b", "c", "a"}} {
		p, err := planner.NewPath(r, chain(given...))
		if err != nil {
			t.Fatalf("%v: %v", given, err)
		}
		if h, err := p.Hash(); err != nil || h != wantHash || !reflect.DeepEqual(nodesOf(p), []string{"a", "b", "c"}) {
			t.Errorf("%v: nodes %v, hash %q, %v; want a, b, c and %q", given, nodesOf(p), h, err, wantHash)
		}
		admitted := []planner.Admission{{NodeID: "a", Edges: []planner.Edge{}}, {NodeID: "b", Edges: chain().Edges[:1]}, {NodeID: "c", Edges: chain().Edges[1:]}}
		if got := p.Admissions(); !reflect.DeepEqual(got, admitted) {
			t.Fatalf("%v: admissions %+v, want %+v", given, got, admitted)
		}
		p.Admissions()[1].Edges[0].DependsOn = "MUTATED"
		if got := p.Admissions(); !reflect.DeepEqual(got, admitted) {
			t.Errorf("writing into the answer changed the plan's admissions: %+v", got)
		}
	}
	if want.Admissions() != nil {
		t.Errorf("a plan built from no graph has admissions %+v", want.Admissions())
	}
}

// Steps with no dependency between them keep the order given.
func TestStepsThatDoNotDependOnEachOtherKeepTheirOrder(t *testing.T) {
	q := planner.PathRequest{GraphVersion: "1.0.0", IntentNode: "sim.node", Roots: []string{"r", "s"}, Edges: []planner.Edge{edge("x", "r"), edge("y", "r"), edge("y", "s")}, Steps: spec("s", "r", "y", "x")}
	p, err := planner.NewPath(reg(t), q)
	if err != nil || !reflect.DeepEqual(nodesOf(p), []string{"s", "r", "y", "x"}) {
		t.Fatalf("nodes %v, %v; want the order given", nodesOf(p), err)
	}
	if got := p.Admissions(); len(got) != 4 || !reflect.DeepEqual(got[2].Edges, q.Edges[1:]) {
		t.Errorf("a step two edges admit: admissions %+v, want both edges on the third", got)
	}
}

// Every way not to be a path is refused by name, with the planner's own refusal code, and gives no plan.
func TestWhatIsNotAPathIsRefused(t *testing.T) {
	with := func(steps string, change func(*planner.PathRequest)) planner.PathRequest {
		q := chain(strings.Fields(steps)...)
		if change != nil {
			change(&q)
		}
		return q
	}
	for name, q := range map[string]planner.PathRequest{
		"a missing edge":                  with("a b c", func(q *planner.PathRequest) { q.Edges = q.Edges[:1] }),
		"a step missing in the middle":    with("a c", nil),
		"no root planned":                 with("b c", nil),
		"a later step alone":              with("c", nil),
		"a node the graph lacks":          with("a z", nil),
		"a repeated node":                 with("a b b", nil),
		"no roots":                        with("a", func(q *planner.PathRequest) { q.Roots = nil }),
		"no graph":                        with("a", func(q *planner.PathRequest) { q.Roots, q.Edges = nil, nil }),
		"a cycle off the path":            with("a", func(q *planner.PathRequest) { q.Edges = append(q.Edges, edge("d", "e"), edge("e", "d")) }),
		"a node that depends on itself":   with("a b", func(q *planner.PathRequest) { q.Edges = append(q.Edges, edge("b", "b")) }),
		"a root with an edge into it":     with("a b", func(q *planner.PathRequest) { q.Edges = append(q.Edges, edge("a", "b")) }),
		"a root that depends on another":  with("a b", func(q *planner.PathRequest) { q.Roots = append(q.Roots, "b") }),
		"a gap in the graph off the path": with("a", func(q *planner.PathRequest) { q.Edges = append(q.Edges, edge("d", "ghost")) }),
		"an edge from an undeclared node": with("a b", func(q *planner.PathRequest) { q.Edges = append(q.Edges, edge("b", "ghost")) }),
		"a node with no name":             with("a", func(q *planner.PathRequest) { q.Roots = append(q.Roots, "") }),
		"a continuation of two steps":     with("b c", func(q *planner.PathRequest) { q.Continuation = true }),
		"a continuation of no step":       with("", func(q *planner.PathRequest) { q.Continuation = true }),
		"a continuation off the graph":    with("z", func(q *planner.PathRequest) { q.Continuation = true }),
	} {
		p, err := planner.NewPath(reg(t), q)
		if !errors.Is(err, planner.ErrNotAPath) || code(err) != registry.CodeIncomplete || len(p.Document().Steps) != 0 || p.Admissions() != nil {
			t.Errorf("%s: plan %v, %v; want no plan and ErrNotAPath", name, nodesOf(p), err)
		}
	}
	if _, err := planner.NewPath(reg(t), with("", nil)); err == nil {
		t.Error("a plan with no step was built")
	}
	if _, err := planner.NewPath(nil, chain("a")); err == nil {
		t.Error("a plan was built with no registry")
	}
	bad := chain("a")
	bad.Steps[0].CapabilityID = reg(t).Prohibited()[0]
	if _, err := planner.NewPath(reg(t), bad); code(err) != registry.CodeProhibited {
		t.Errorf("a prohibited capability on a path: %v; want %s", err, registry.CodeProhibited)
	}
}

// A1258: a continuation is the one next step; the admission says that the planner relied on the caller for what the step depends on. A root depends on nothing.
func TestAContinuationIsAdmittedByItsEdgeAndSaysTheDependencyIsNotInThePlan(t *testing.T) {
	for id, want := range map[string]planner.Admission{"a": {NodeID: "a", Edges: []planner.Edge{}}, "c": {NodeID: "c", Edges: chain().Edges[1:], Continued: true}} {
		q := chain(id)
		q.Continuation = true
		p, err := planner.NewPath(reg(t), q)
		if err != nil || !reflect.DeepEqual(p.Admissions(), []planner.Admission{want}) {
			t.Errorf("%s: admissions %+v, %v; want %+v", id, p.Admissions(), err, want)
		}
	}
}

// A long chain given backwards is ordered, not refused and not slow.
func TestALongChainGivenBackwardsIsOrdered(t *testing.T) {
	const n = 5000
	q := planner.PathRequest{GraphVersion: "1.0.0", IntentNode: "sim.node", Roots: []string{"n0"}}
	ids := make([]string, n)
	for i := range ids {
		ids[n-1-i] = fmt.Sprintf("n%d", i)
		if i > 0 {
			q.Edges = append(q.Edges, edge(fmt.Sprintf("n%d", i), fmt.Sprintf("n%d", i-1)))
		}
	}
	q.Steps = spec(ids...)
	p, err := planner.NewPath(reg(t), q)
	if err != nil {
		t.Fatal(err)
	}
	if got := nodesOf(p); got[0] != "n0" || got[n-1] != fmt.Sprintf("n%d", n-1) {
		t.Errorf("first %s, last %s", got[0], got[n-1])
	}
}

// genGraph draws an acyclic graph over n0, n1 and so on, with its nodes in a random file order.
func genGraph(t *rapid.T) (q planner.PathRequest, nodes []string) {
	n := rapid.IntRange(1, 8).Draw(t, "nodes")
	for i := range n {
		id := fmt.Sprintf("n%d", i)
		nodes = append(nodes, id)
		var on []int
		if i > 0 {
			on = rapid.SliceOfNDistinct(rapid.IntRange(0, i-1), 0, min(i, 3), rapid.ID).Draw(t, "deps of "+id)
		}
		if len(on) == 0 {
			q.Roots = append(q.Roots, id)
		}
		for _, d := range on {
			q.Edges = append(q.Edges, edge(id, fmt.Sprintf("n%d", d)))
		}
	}
	q.GraphVersion, q.IntentNode, q.Edges = "1.0.0", "sim.node", rapid.Permutation(q.Edges).Draw(t, "edge order")
	return q, rapid.Permutation(nodes).Draw(t, "file order")
}

// notPath says, independently of the package, why a node list is not a path of the graph; "" when it is one.
func notPath(q planner.PathRequest, ids []string) string {
	before := map[string]bool{}
	for _, id := range ids {
		reached := false
		for _, r := range q.Roots {
			reached = reached || r == id
		}
		for _, e := range q.Edges {
			if e.NodeID == id {
				if reached = true; !before[e.DependsOn] {
					return id + " comes before " + e.DependsOn
				}
			}
		}
		if !reached || before[id] {
			return id + " is not reached, or repeats"
		}
		before[id] = true
	}
	return ""
}

// REQ-AG-003, the acceptance property: over random graphs and random sets of steps, every plan that is built is a path of the graph over exactly those steps, a set that has a path is always
// planned, and one that has none never is.
func TestEveryPlanIsAPathOfTheGraph(t *testing.T) {
	r := reg(t)
	rapid.Check(t, func(rt *rapid.T) {
		q, nodes := genGraph(rt)
		asked := nodes[:rapid.IntRange(1, len(nodes)).Draw(rt, "asked")]
		if len(q.Edges) > 0 && rapid.IntRange(0, 3).Draw(rt, "drop an edge") == 0 {
			q.Edges = q.Edges[1:]
		}
		q.Steps = spec(asked...)
		in := map[string]bool{}
		for _, id := range asked {
			in[id] = true
		}
		declared := map[string]bool{}
		for _, id := range q.Roots {
			declared[id] = true
		}
		for _, e := range q.Edges {
			declared[e.NodeID] = true
		}
		possible := true
		for _, id := range asked {
			possible = possible && declared[id]
		}
		for _, e := range q.Edges {
			possible = possible && declared[e.DependsOn] && (!in[e.NodeID] || in[e.DependsOn])
		}
		p, err := planner.NewPath(r, q)
		if !possible {
			if !errors.Is(err, planner.ErrNotAPath) || len(p.Document().Steps) != 0 {
				rt.Fatalf("%v of %+v: plan %v, %v; want ErrNotAPath", asked, q, nodesOf(p), err)
			}
			return
		}
		if err != nil {
			rt.Fatalf("%v of %+v has a path and was refused: %v", asked, q, err)
		}
		got := nodesOf(p)
		if why := notPath(q, got); why != "" || len(got) != len(asked) {
			rt.Fatalf("plan %v for %v of %+v is not a path: %s", got, asked, q, why)
		}
		if notPath(q, asked) == "" && !reflect.DeepEqual(got, asked) {
			rt.Fatalf("%v was a path already and came back as %v", asked, got)
		}
		for i, a := range p.Admissions() {
			var into []planner.Edge
			for _, e := range q.Edges {
				if e.NodeID == got[i] {
					into = append(into, e)
				}
			}
			if a.NodeID != got[i] || a.Continued || len(a.Edges) != len(into) || len(into) > 0 && !reflect.DeepEqual(a.Edges, into) {
				rt.Fatalf("step %d (%s): admission %+v, want the edges %+v", i, got[i], a, into)
			}
		}
	})
}

// REQ-AG-003: "a plan that is not a path in the graph SHALL be unrepresentable". New does not see the graph, so no product code outside this package may build a plan with it.
func TestNoProductCodeBuildsAPlanWithoutTheGraph(t *testing.T) {
	files := 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if files++; strings.Contains(string(b), "planner.New(") || strings.Contains(string(b), "planner.New\n") {
			t.Errorf("%s builds a plan with planner.New; use planner.NewPath", path)
		}
		return nil
	})
	if err != nil || files < 100 {
		t.Fatalf("read %d files, %v; the check is vacuous", files, err)
	}
}
