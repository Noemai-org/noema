package planner

import (
	"errors"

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

// NewPath is a stub: it does not look at the graph yet.
func NewPath(reg *registry.Registry, r PathRequest) (Plan, error) {
	return New(reg, r.GraphVersion, r.IntentNode, r.Steps)
}

// Admissions is a stub.
func (p Plan) Admissions() []Admission { return nil }
