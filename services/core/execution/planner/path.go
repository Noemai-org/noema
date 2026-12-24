package planner

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/registry"
)

// ErrNotAPath marks a refusal by the action graph: the steps are not a path of it, or it is not a graph a path can be read from (REQ-AG-003). There is then no plan.
var ErrNotAPath = errors.New("the steps are not a path of the action graph")

// Edge is one declared edge of the pack's action graph: NodeID depends on DependsOn. Condition is the pack's predicate, "" when it declares none.
type Edge struct {
	NodeID    string
	DependsOn string
	Condition string
}

// PathRequest is what NewPath plans: the steps the caller found authorized and runnable, and the graph they must be a path of.
type PathRequest struct {
	GraphVersion string
	IntentNode   string
	Roots        []string
	Edges        []Edge
	Steps        []StepSpec
	// Continuation says that this is the one next step after a verified one (A1258): what the step depends on is not in this plan, because it has already run. The planner holds no execution
	// history, so this is the caller's claim, and the step's Admission says that it was relied on.
	Continuation bool
}

// Admission is how one plan step was reached: a declared root (no edge), or every declared edge into its node. It is not part of the plan document, so it changes neither plan.v1 nor the hash.
type Admission struct {
	NodeID string
	Edges  []Edge
	// Continued is true when the nodes the edges depend on are not steps of this plan (PathRequest.Continuation).
	Continued bool
}

// NewPath builds a plan that is a path of the action graph (REQ-AG-003): every step is a declared root, or comes after every node it depends on. The steps keep the order given unless a step
// is given before one it depends on. It refuses with ErrNotAPath a graph with a cycle, an edge from an undeclared node or a root with an edge into it, and a step that repeats, that the graph
// does not declare, or that depends on a node that is not a step. Everything New refuses is refused here too. It evaluates no predicate: the caller asks which steps are runnable first.
func NewPath(reg *registry.Registry, r PathRequest) (Plan, error) {
	steps, admitted, err := r.path()
	if err != nil {
		return Plan{}, err
	}
	p, err := New(reg, r.GraphVersion, r.IntentNode, steps)
	if err != nil {
		return Plan{}, err
	}
	p.admitted = admitted
	return p, nil
}

// Admissions returns, in step order, how each step was admitted. It is a copy, and nil for a plan that New built from no graph.
func (p Plan) Admissions() []Admission {
	if p.admitted == nil {
		return nil
	}
	out := make([]Admission, len(p.admitted))
	for i, a := range p.admitted {
		a.Edges = append([]Edge{}, a.Edges...)
		out[i] = a
	}
	return out
}

func notAPath(format string, args ...any) error {
	return fmt.Errorf("%w: %w", ErrNotAPath, refuse(format, args...))
}

// path orders the steps along the graph and says how each was admitted.
func (r PathRequest) path() ([]StepSpec, []Admission, error) {
	into, err := r.edgesInto()
	if err != nil {
		return nil, nil, err
	}
	specs, ids := make(map[string]StepSpec, len(r.Steps)), make([]string, 0, len(r.Steps))
	for _, s := range r.Steps {
		if _, repeated := specs[s.NodeID]; repeated {
			return nil, nil, notAPath("node %q repeats", s.NodeID)
		}
		if _, declared := into[s.NodeID]; !declared {
			return nil, nil, notAPath("node %q is neither a declared root nor reached by a declared edge", s.NodeID)
		}
		specs[s.NodeID] = s
		ids = append(ids, s.NodeID)
	}
	if r.Continuation && len(ids) != 1 {
		return nil, nil, notAPath("a continuation plans exactly one step, not %d", len(ids))
	}
	if !r.Continuation {
		if ids, err = inOrder(ids, into); err != nil {
			return nil, nil, err
		}
	}
	steps, admitted := make([]StepSpec, 0, len(ids)), make([]Admission, 0, len(ids))
	for _, id := range ids {
		s, planned := specs[id]
		if !planned {
			return nil, nil, notAPath("a step depends on node %q, which is not a step of the plan", id)
		}
		steps = append(steps, s)
		admitted = append(admitted, Admission{NodeID: id, Edges: append([]Edge{}, into[id]...), Continued: r.Continuation && len(into[id]) > 0})
	}
	return steps, admitted, nil
}

// edgesInto is every declared node with the edges into it (none for a root). A graph no path can be read from is refused whole, whichever steps are asked for.
func (r PathRequest) edgesInto() (map[string][]Edge, error) {
	into := make(map[string][]Edge, len(r.Roots)+len(r.Edges))
	for _, id := range r.Roots {
		into[id] = nil
	}
	ids := append([]string{}, r.Roots...)
	for _, e := range r.Edges {
		if edges, declared := into[e.NodeID]; declared && len(edges) == 0 {
			return nil, notAPath("root %q has an edge into it", e.NodeID)
		}
		into[e.NodeID] = append(into[e.NodeID], e)
		ids = append(ids, e.NodeID)
	}
	if _, unnamed := into[""]; unnamed {
		return nil, notAPath("the graph declares a node with no name")
	}
	for _, e := range r.Edges {
		if _, declared := into[e.DependsOn]; !declared {
			return nil, notAPath("node %q depends on %q, which is neither a declared root nor reached by a declared edge", e.NodeID, e.DependsOn)
		}
	}
	_, err := inOrder(ids, into)
	return into, err
}

// inOrder returns the nodes, and every node they depend on, each after all it depends on. A node already in place stays where it was given. A cycle is refused.
func inOrder(ids []string, into map[string][]Edge) ([]string, error) {
	placed, out := make(map[string]bool, len(into)), make([]string, 0, len(ids)) // no entry: not visited; false: being visited; true: in out
	var visit func(id string) error
	visit = func(id string) error {
		if done, visited := placed[id]; done {
			return nil
		} else if visited {
			return notAPath("node %q depends on itself", id)
		}
		placed[id] = false
		for _, e := range into[id] {
			if err := visit(e.DependsOn); err != nil {
				return err
			}
		}
		placed[id] = true
		out = append(out, id)
		return nil
	}
	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return out, nil
}
