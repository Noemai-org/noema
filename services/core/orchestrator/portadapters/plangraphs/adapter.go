package plangraphs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// Graph reads the PlanContext of the request through the Contexts port and plans with it (GraphWith). An error of the port is a dependency failure, never a refusal.
func (a Adapter) Graph(ctx context.Context, r intake.PlanRequest) (trustport.PlanGraph, error) {
	if a.Contexts == nil {
		return trustport.PlanGraph{}, trustport.ErrConfig
	}
	pc, err := a.Contexts.PlanContext(ctx, r)
	if err != nil {
		return trustport.PlanGraph{}, fmt.Errorf("plangraphs: read the plan context: %w", err)
	}
	g, err := a.GraphWith(ctx, r, pc)
	if err != nil && errors.Is(err, trustport.ErrPlanGraphInvalid) {
		return g, named(err)
	}
	return g, err
}

// named adds to a refusal, for the caller's report, which refusal it is, from a fixed vocabulary and by the typed error (never by its text). The error stays what it was (A1264).
func named(err error) error {
	for _, c := range []struct {
		is   error
		name string
	}{
		{ErrParamSource, "param_source"}, {ErrUnresolvedSlot, "unresolved_slot"}, {ErrTargetMismatch, "target_mismatch"}, {ErrWrongIntent, "wrong_intent"},
		{ErrMapValue, "map_value"}, {ErrNotPlannable, "not_plannable"}, {ErrSlotKind, "slot_kind"}, {ErrFreeText, "free_text"}, {errRunnableNone, "no_runnable_none_named"},
		{errRunnableNotInGraph, "no_runnable_not_in_graph"}, {ErrNoRunnable, "no_runnable"}, {ErrAmbiguousNode, "ambiguous_node"}, {ErrNoGraph, "no_graph"},
	} {
		if errors.Is(err, c.is) {
			var absent absentError
			if c.is == ErrNotPlannable && errors.As(err, &absent) {
				return namedRefusal{name: c.name + "_" + absent.token(), err: err} // A1401: which fact, policy param or packet is absent, by its pack name
			}
			return namedRefusal{name: c.name, err: err}
		}
	}
	return namedRefusal{name: "other", err: err}
}

type namedRefusal struct {
	name string
	err  error
}

func (n namedRefusal) Error() string      { return n.err.Error() }
func (n namedRefusal) Unwrap() error      { return n.err }
func (n namedRefusal) PlanReason() string { return n.name }

// GraphWith returns the RUNNABLE steps of the pack's action graph for the request's intent node, in the pack's order, with the graph's roots and edges for the planner to hold them to, each with its params built from the admitted intent's
// RESOLVED slots, the pack's own values, and the policy params, facts and evidence packet of pc, and from nothing else (INV-02, AGENT-09). Every step's TargetRef is the stored
// intent's target (plan.v1 has none; INV-18). A refusal wraps trustport.ErrPlanGraphInvalid, which the Planner maps to intake.ErrPlanInvalid; an error of a port is returned as a
// dependency failure and is never ErrPlanGraphInvalid. Every returned value is a copy.
func (a Adapter) GraphWith(ctx context.Context, r intake.PlanRequest, pc PlanContext) (trustport.PlanGraph, error) {
	if a.Pack == nil || a.Intents == nil || a.MaxTextBytes <= 0 {
		return trustport.PlanGraph{}, trustport.ErrConfig
	}
	in, err := a.Intents.Slots(ctx, r.TenantID, r.IntentID, r.IntentVersion)
	if err != nil {
		return trustport.PlanGraph{}, fmt.Errorf("plangraphs: read the admitted intent: %w", err)
	}
	if in.TenantID != r.TenantID || in.IntentID != r.IntentID || in.Version != r.IntentVersion || in.IntentNode != r.IntentNode || in.IntentHash != r.IntentHash {
		return trustport.PlanGraph{}, fmt.Errorf("%w: the stored intent is not the one requested", ErrWrongIntent)
	}
	pg, err := a.Pack.ActionGraph(ctx, r.IntentNode)
	switch {
	case errors.Is(err, ErrNoGraph):
		return trustport.PlanGraph{}, fmt.Errorf("%w: %w", trustport.ErrPlanGraphInvalid, err)
	case err != nil:
		return trustport.PlanGraph{}, fmt.Errorf("plangraphs: read the pack's action graph: %w", err)
	}
	if pg.IntentNode != r.IntentNode {
		return trustport.PlanGraph{}, fmt.Errorf("%w: the graph is for %q, not %q", ErrWrongIntent, pg.IntentNode, r.IntentNode)
	}
	if len(pg.Steps) == 0 {
		return trustport.PlanGraph{}, fmt.Errorf("%w: the graph has no step", trustport.ErrPlanGraphInvalid)
	}
	if in.TargetRef == "" {
		return trustport.PlanGraph{}, fmt.Errorf("%w: the admitted intent names no target", ErrTargetMismatch)
	}
	if !r.WriteRequired && len(pc.Runnable) == 0 {
		// A1264 (A1257b): a read names no capability to run and its plan has no step (the Planner's read plan takes only the graph version), so there is no runnable set to ask for. A read
		// that does name capabilities is built as before, so it gets no looser rule.
		return trustport.PlanGraph{GraphVersion: pg.GraphVersion, Steps: []trustport.PlanGraphStep{}}, nil
	}
	runnable, err := runnableSet(pg, pc.Runnable)
	if err != nil {
		return trustport.PlanGraph{}, err
	}
	out := trustport.PlanGraph{GraphID: pg.GraphID, GraphVersion: pg.GraphVersion, Roots: append([]string{}, pg.Roots...), Edges: append([]planner.Edge{}, pg.Edges...), Steps: make([]trustport.PlanGraphStep, 0, len(runnable))}
	for _, s := range pg.Steps {
		if !runnable[s.CapabilityID] {
			continue
		}
		if s.TargetRef != "" && s.TargetRef != in.TargetRef {
			return trustport.PlanGraph{}, fmt.Errorf("%w: step %q", ErrTargetMismatch, s.NodeID)
		}
		params, err := buildParams(s, pg.Slots, in.Slots, pc, a.MaxTextBytes)
		if err != nil {
			return trustport.PlanGraph{}, err
		}
		out.Steps = append(out.Steps, trustport.PlanGraphStep{NodeID: s.NodeID, CapabilityID: s.CapabilityID, TargetRef: in.TargetRef, Params: params,
			Preconditions: append([]string{}, s.Preconditions...), Postconditions: append([]string{}, s.Postconditions...)})
	}
	return out, nil
}

// runnableSet is the set of capability ids to plan. It must be non-empty and every id must be the capability of exactly one node of the graph: a runnable id the graph does not have is refused, and so is
// one that two nodes name.
func runnableSet(pg PackGraph, ids []string) (map[string]bool, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: %w: the request names none", ErrNoRunnable, errRunnableNone)
	}
	inGraph := make(map[string]int, len(pg.Steps))
	for _, s := range pg.Steps {
		inGraph[s.CapabilityID]++
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if inGraph[id] == 0 {
			return nil, fmt.Errorf("%w: %w: %q", ErrNoRunnable, errRunnableNotInGraph, id)
		}
		if inGraph[id] > 1 {
			return nil, fmt.Errorf("%w: %q", ErrAmbiguousNode, id)
		}
		set[id] = true
	}
	return set, nil
}

// buildParams builds the params of one step from its declarations. A declaration with an empty or repeated name, or with a kind outside the six, is refused.
func buildParams(s PackStep, decls map[string]SlotDecl, slots map[string]SlotValue, pc PlanContext, maxText int) (map[string]any, error) {
	params := make(map[string]any, len(s.Params))
	for _, p := range s.Params {
		if p.Name == "" {
			return nil, fmt.Errorf("%w: step %q has a param with no name", ErrParamSource, s.NodeID)
		}
		if _, dup := params[p.Name]; dup {
			return nil, fmt.Errorf("%w: step %q declares param %q twice", ErrParamSource, s.NodeID, p.Name)
		}
		v, err := paramValue(p, s.CapabilityID, decls, slots, pc, maxText)
		if err != nil {
			return nil, fmt.Errorf("step %q param %q: %w", s.NodeID, p.Name, err)
		}
		params[p.Name] = v
	}
	return params, nil
}

func paramValue(p ParamSpec, capabilityID string, decls map[string]SlotDecl, slots map[string]SlotValue, pc PlanContext, maxText int) (any, error) {
	switch p.Kind {
	case KindConst:
		return copyData(p.Value)
	case KindSlot:
		return resolvedSlot(p, decls, slots, maxText)
	case KindMap:
		return mapped(p, decls, slots, maxText)
	case KindFact:
		return present(p.Ref, pc.Facts[p.Ref])
	case KindPolicyParam:
		return present(p.Ref, pc.PolicyParams[capabilityID][p.Ref])
	case KindEvidencePacket:
		return present("evidence packet", pc.EvidencePacket)
	}
	return nil, ErrParamSource
}

// present returns a run-time value, or ErrNotPlannable when it is absent or empty. An unnamed fact or policy param is a bad declaration.
func present(name, v string) (any, error) {
	if name == "" {
		return nil, ErrParamSource
	}
	if v == "" {
		return nil, fmt.Errorf("%w: %q: %w", ErrNotPlannable, name, absentError{name: name})
	}
	return v, nil
}

// absentError carries the pack's name of a run-time value that is absent, for the refusal's report (A1401). Only the name, never a value.
type absentError struct{ name string }

func (e absentError) Error() string { return "absent" }

// token is the name reduced to lower-case letters, digits and underscores, so a report can carry it (AGENT-13); any other character becomes an underscore.
func (e absentError) token() string {
	b := []byte(strings.ToLower(e.name))
	for i, c := range b {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			b[i] = '_'
		}
	}
	return string(b)
}

// mapped looks the RESOLVED value of the slot up in the pack's map. A value that is not a string key of the map is refused, never passed through.
func mapped(p ParamSpec, decls map[string]SlotDecl, slots map[string]SlotValue, maxText int) (any, error) {
	if len(p.Map) == 0 {
		return nil, fmt.Errorf("%w: a map param declares no values", ErrParamSource)
	}
	for _, code := range p.Map {
		if code == "" {
			return nil, fmt.Errorf("%w: a map param declares an empty code", ErrParamSource)
		}
	}
	if p.Slot == "" {
		return nil, ErrParamSource
	}
	sv, have := slots[p.Slot]
	if !have || !sv.Resolved {
		return nil, ErrUnresolvedSlot
	}
	if err := checkSlot(p, decls[p.Slot], sv, maxText); err != nil {
		return nil, err
	}
	key, ok := sv.Value.(string)
	if !ok {
		return nil, ErrMapValue
	}
	code, found := p.Map[key]
	if !found {
		return nil, ErrMapValue
	}
	return code, nil
}

func resolvedSlot(p ParamSpec, decls map[string]SlotDecl, slots map[string]SlotValue, maxText int) (any, error) {
	if p.Slot == "" {
		return nil, ErrParamSource
	}
	sv, ok := slots[p.Slot]
	if !ok || !sv.Resolved {
		return nil, ErrUnresolvedSlot
	}
	if err := checkSlot(p, decls[p.Slot], sv, maxText); err != nil {
		return nil, err
	}
	return copyData(sv.Value)
}

// checkSlot refuses, before the value is used: a slot the node does not declare with a valid kind (Enum is not a slot type); a param whose declared kind or resource kind is not
// the node slot's; a value whose own kind or resource kind is not the node slot's (A454, interim, relayed, not yet committed: the node slot is the single authority); and a
// string in the value with a digit run over four or longer than maxText (AGENT-13).
func checkSlot(p ParamSpec, d SlotDecl, sv SlotValue, maxText int) error {
	switch d.Kind {
	case SlotKindResource:
		if d.ResourceKind == "" {
			return fmt.Errorf("%w: the node's Resource slot %q declares no resource kind", ErrSlotKind, p.Slot)
		}
	case SlotKindQuantity, SlotKindParty, SlotKindTimeRef, SlotKindReference:
		if d.ResourceKind != "" {
			return fmt.Errorf("%w: the node's %s slot %q declares a resource kind", ErrSlotKind, d.Kind, p.Slot)
		}
	default:
		return fmt.Errorf("%w: the node declares slot %q with kind %q", ErrSlotKind, p.Slot, d.Kind)
	}
	if p.SlotKind != d.Kind || p.ResourceKind != d.ResourceKind {
		return fmt.Errorf("%w: the param declares %q/%q, the node slot is %q/%q", ErrSlotKind, p.SlotKind, p.ResourceKind, d.Kind, d.ResourceKind)
	}
	if sv.Kind != d.Kind || sv.ResourceKind != d.ResourceKind {
		return fmt.Errorf("%w: value kind %q/%q, the node slot is %q/%q", ErrSlotKind, sv.Kind, sv.ResourceKind, d.Kind, d.ResourceKind)
	}
	return checkText(sv.Value, maxText)
}

// checkText walks plain data and refuses a string longer than maxText bytes or holding five or more digits in a row.
func checkText(v any, maxText int) error {
	switch x := v.(type) {
	case string:
		if len(x) > maxText {
			return ErrFreeText
		}
		run := 0
		for i := 0; i < len(x); i++ {
			if x[i] >= '0' && x[i] <= '9' {
				if run++; run > 4 {
					return ErrFreeText
				}
			} else {
				run = 0
			}
		}
	case map[string]any:
		for k, e := range x {
			if err := checkText(k, maxText); err != nil {
				return err
			}
			if err := checkText(e, maxText); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range x {
			if err := checkText(e, maxText); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyData deep-copies plain data: strings, booleans, integers, and maps and slices of them. Floats (and a json.Number that is not an integer) are refused, because money is
// integer minor units; anything else, nil included, is refused, so a param is always plain data.
func copyData(v any) (any, error) {
	switch x := v.(type) {
	case string, bool, int, int32, int64:
		return x, nil
	case json.Number:
		if strings.ContainsAny(string(x), ".eE") {
			return nil, fmt.Errorf("%w: a number that is not an integer", ErrParamSource)
		}
		return x, nil
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			c, err := copyData(e)
			if err != nil {
				return nil, err
			}
			m[k] = c
		}
		return m, nil
	case []any:
		l := make([]any, 0, len(x))
		for _, e := range x {
			c, err := copyData(e)
			if err != nil {
				return nil, err
			}
			l = append(l, c)
		}
		return l, nil
	}
	return nil, fmt.Errorf("%w: a value that is not plain data", ErrParamSource)
}

var (
	errRunnableNone       = errors.New("plangraphs: the request names no runnable capability")
	errRunnableNotInGraph = errors.New("plangraphs: a runnable capability is not in the graph")
)
