package trustport

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// readSchemaVersion is the plan.v1 version the planner hashes under.
const readSchemaVersion = "1.0"

// ErrPlanGraphInvalid is what a PlanGraphs implementation returns for an intent node whose action graph cannot give a plan (unknown node, a cycle, a missing step).
var ErrPlanGraphInvalid = errors.New("trustport: the action graph gives no plan for the intent node")

// PlanGraphStep is one step of an action graph, as data.
type PlanGraphStep struct {
	NodeID         string
	CapabilityID   string
	TargetRef      string
	Params         map[string]any
	Preconditions  []string
	Postconditions []string
}

// PlanGraph is the action graph of one intent node with its version: the steps to plan now, in the pack's order, and the declared roots and edges of the WHOLE graph, which the planner
// holds the steps to (REQ-AG-003).
type PlanGraph struct {
	GraphID      string // the pack's id of the graph, for the Record only (A1956); optional
	GraphVersion string
	Roots        []string
	Edges        []planner.Edge
	Steps        []PlanGraphStep
}

// PlanGraphs reads the pack's action graph for the intent node of a request. The composition fills it.
type PlanGraphs interface {
	Graph(ctx context.Context, r intake.PlanRequest) (PlanGraph, error)
}

// BuildFunc builds a plan; planner.NewPath is the default.
type BuildFunc func(reg *registry.Registry, r planner.PathRequest) (planner.Plan, error)

// Magnitudes names, for a governed capability, the plan parameter that holds the magnitude the write moves and the unit the pack declares for it (GW1, A1320; REQ-CAP-006, REQ-TRU-014;
// A1069). The composition fills it from the capability descriptors and the pack's limits; the adapter holds no parameter name and no unit (INV-14).
type Magnitudes interface {
	MagnitudeOf(capabilityID string) (parameter, unit string, ok bool)
}

// PlannerAdapter implements intake.Planner over execution/planner.
type PlannerAdapter struct {
	Registry   *registry.Registry
	Graphs     PlanGraphs
	Build      BuildFunc
	Magnitudes Magnitudes // optional: nil means no step carries a magnitude
}

var _ intake.Planner = PlannerAdapter{}

// Plan builds the plan for the request. A write gets the steps of the intent node's action graph, as a path of it, each with the hash of its params; a read gets no step and the
// hash of the empty plan (ruling A205 Q3, relayed, not yet committed). A refusal of the graph, the registry or the planner is intake.ErrPlanInvalid; every other error is
// returned as a dependency failure and is never ErrPlanInvalid.
func (p PlannerAdapter) Plan(ctx context.Context, r intake.PlanRequest) (intake.Plan, error) {
	if p.Registry == nil || p.Graphs == nil {
		return intake.Plan{}, ErrConfig
	}
	g, err := p.Graphs.Graph(ctx, r)
	switch {
	case errors.Is(err, ErrPlanGraphInvalid):
		return intake.Plan{}, refusal("graph_invalid", fmt.Errorf("%w: %w", intake.ErrPlanInvalid, err))
	case err != nil:
		return intake.Plan{}, fmt.Errorf("trustport: read the action graph: %w", err)
	}
	if !r.WriteRequired {
		return p.readPlan(g, r)
	}
	if err := noRepeatedNode(g.Steps); err != nil {
		return intake.Plan{}, refusal("repeated_node", err)
	}
	specs, targets := make([]planner.StepSpec, 0, len(g.Steps)), make(map[string]string, len(g.Steps))
	for _, s := range g.Steps {
		params, err := p.magnitudeAsInteger(s)
		if err != nil {
			return intake.Plan{}, refusal("magnitude_text", err)
		}
		specs = append(specs, planner.StepSpec{NodeID: s.NodeID, CapabilityID: s.CapabilityID, Params: params, Preconditions: s.Preconditions, Postconditions: s.Postconditions})
		targets[s.NodeID] = s.TargetRef
	}
	build := p.Build
	if build == nil {
		build = planner.NewPath
	}
	built, err := build(p.Registry, planner.PathRequest{GraphVersion: g.GraphVersion, IntentNode: r.IntentNode, Roots: g.Roots, Edges: g.Edges, Steps: specs, Continuation: r.Continuation})
	if err != nil {
		return intake.Plan{}, planError(err)
	}
	hash, err := built.Hash()
	if err != nil {
		return intake.Plan{}, planError(err)
	}
	doc := built.Document()
	if len(doc.Steps) != len(g.Steps) {
		return intake.Plan{}, refusal("step_count", fmt.Errorf("%w: the plan has %d steps for %d in the graph", intake.ErrPlanInvalid, len(doc.Steps), len(g.Steps)))
	}
	out := intake.Plan{Hash: hash, Steps: make([]intake.PlanStep, 0, len(doc.Steps))}
	for i, s := range doc.Steps {
		ph, err := crypto.HashOf(s.Params)
		if err != nil {
			return intake.Plan{}, refusal("params_hash", fmt.Errorf("%w: hash the params of step %d: %v", intake.ErrPlanInvalid, i, err))
		}
		out.Steps = append(out.Steps, intake.PlanStep{CapabilityID: string(s.CapabilityId), TargetRef: targets[string(s.NodeId)], ParamsHash: ph, Magnitude: p.magnitudeOf(string(s.CapabilityId), s.Params)})
	}
	out.Path = pathOf(g.GraphID, doc, built.Admissions())
	return out, nil
}

// pathOf is how the graph admitted the plan's steps, for the Record (REQ-AG-003, A1956). It is read from the built plan and from nothing the pack says beside it.
func pathOf(graphID string, doc contracts.PlanV1, admitted []planner.Admission) *intake.PlanPath {
	p := &intake.PlanPath{GraphID: graphID, GraphVersion: string(doc.GraphVersion), IntentNode: string(doc.IntentNode), Nodes: make([]string, 0, len(doc.Steps)), Edges: []intake.PlanEdge{}}
	for _, s := range doc.Steps {
		p.Nodes = append(p.Nodes, string(s.NodeId))
	}
	for i, a := range admitted {
		for _, e := range a.Edges {
			p.Edges = append(p.Edges, intake.PlanEdge{Step: i, DependsOn: e.DependsOn, Node: e.NodeID})
		}
	}
	return p
}

// magnitudeAsInteger returns the step's params with the magnitude parameter as an integer. A fact reaches the plan as text, and the capability's schema asks for an integer, so the
// planner converts, and only from plain decimal digit text (A1325): no sign, no point, no separator, no leading zero or other leading character, no overflow, nothing empty. Anything
// else is refused and the action is not planned. A value that is already a number is left alone. The params of the graph are never changed in place.
func (p PlannerAdapter) magnitudeAsInteger(s PlanGraphStep) (map[string]any, error) {
	if p.Magnitudes == nil {
		return s.Params, nil
	}
	param, _, ok := p.Magnitudes.MagnitudeOf(s.CapabilityID)
	if !ok || param == "" {
		return s.Params, nil
	}
	text, isText := s.Params[param].(string)
	if !isText {
		return s.Params, nil
	}
	n, err := plainDecimal(text)
	if err != nil {
		return nil, fmt.Errorf("%w: step %q param %q is not plain decimal digit text", intake.ErrPlanInvalid, s.NodeID, param)
	}
	out := make(map[string]any, len(s.Params))
	for k, v := range s.Params {
		out[k] = v
	}
	out[param] = n
	return out, nil
}

// plainDecimal parses text made only of the digits 0 to 9, with no leading zero.
func plainDecimal(text string) (int, error) {
	if text == "" || text[0] == '0' {
		return 0, errNotPlainDecimal
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return 0, errNotPlainDecimal
		}
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, errNotPlainDecimal
	}
	return n, nil
}

var errNotPlainDecimal = errors.New("not plain decimal digit text")

// magnitudeOf reads the step's magnitude from the parameter the pack names for the capability. Anything but a whole number of at least one, as text or as a number, gives none: the
// finality gate then has no magnitude and escalates (fail closed). It never reads a float.
func (p PlannerAdapter) magnitudeOf(capabilityID string, params map[string]contracts.PlanV1StepsItemParamsValue) *intake.PlanMagnitude {
	if p.Magnitudes == nil {
		return nil
	}
	param, unit, ok := p.Magnitudes.MagnitudeOf(capabilityID)
	if !ok || param == "" || unit == "" {
		return nil
	}
	raw, ok := params[param]
	if !ok {
		return nil
	}
	n, err := plainDecimal(string(raw))
	if err != nil {
		return nil
	}
	return &intake.PlanMagnitude{Value: int64(n), Unit: unit}
}

// readPlan is the plan of a read: the plan.v1 document with no step, hashed the way the planner hashes a plan. It still needs a graph version and an intent node.
func (p PlannerAdapter) readPlan(g PlanGraph, r intake.PlanRequest) (intake.Plan, error) {
	if g.GraphVersion == "" || r.IntentNode == "" {
		return intake.Plan{}, refusal("no_graph_version_or_node", fmt.Errorf("%w: a plan needs a graph version and an intent node", intake.ErrPlanInvalid))
	}
	doc := contracts.PlanV1{SchemaVersion: readSchemaVersion, GraphVersion: contracts.CommonV1Semver(g.GraphVersion), IntentNode: contracts.CommonV1PackId(r.IntentNode),
		Steps: []contracts.PlanV1StepsItem{}}
	h, err := crypto.HashOf(doc)
	if err != nil {
		return intake.Plan{}, fmt.Errorf("%w: hash the empty plan: %v", intake.ErrPlanInvalid, err)
	}
	return intake.Plan{Hash: h, Steps: []intake.PlanStep{}}, nil
}

// noRepeatedNode refuses a step list that visits a node twice: a linear plan cannot hold a cycle, so a repeat is one (safer reading).
func noRepeatedNode(steps []PlanGraphStep) error {
	seen := make(map[string]bool, len(steps))
	for _, s := range steps {
		if seen[s.NodeID] {
			return fmt.Errorf("%w: node %q repeats, the graph has a cycle", intake.ErrPlanInvalid, s.NodeID)
		}
		seen[s.NodeID] = true
	}
	return nil
}

// planError maps the planner's own refusals (a *registry.Error with one of the three codes it raises) to ErrPlanInvalid; any other error is a dependency failure.
func planError(err error) error {
	if errors.Is(err, planner.ErrNotAPath) {
		return refusal("not_a_path", fmt.Errorf("%w: %w", intake.ErrPlanInvalid, err))
	}
	var re *registry.Error
	if errors.As(err, &re) {
		switch re.Code {
		case registry.CodeNotRegistered:
			return refusal("not_registered", fmt.Errorf("%w: %w", intake.ErrPlanInvalid, err))
		case registry.CodeProhibited:
			return refusal("prohibited", fmt.Errorf("%w: %w", intake.ErrPlanInvalid, err))
		case registry.CodeIncomplete:
			return refusal("incomplete", fmt.Errorf("%w: %w", intake.ErrPlanInvalid, err))
		}
	}
	return fmt.Errorf("trustport: build the plan: %w", err)
}

// planRefusal is an ErrPlanInvalid that also names which refusal it is, from a fixed vocabulary, so the intake can report it (A1264). It never carries a value.
type planRefusal struct {
	reason string
	err    error
}

func (r planRefusal) Error() string      { return r.err.Error() }
func (r planRefusal) Unwrap() error      { return r.err }
func (r planRefusal) PlanReason() string { return r.reason }

// refusal marks err as the named refusal. When err already names a finer reason, the two are joined (graph_invalid_unresolved_slot).
func refusal(reason string, err error) error {
	var inner interface{ PlanReason() string }
	if errors.As(err, &inner) {
		reason += "_" + inner.PlanReason()
	}
	return planRefusal{reason: reason, err: err}
}
