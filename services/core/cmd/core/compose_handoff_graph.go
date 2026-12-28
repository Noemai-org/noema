package main

import (
	"context"
	"errors"
	"slices"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// handoffGraphVersion is the version of the one-step graph below. It is part of the plan's hash: a change of the params needs a new one, or a grant in flight would name a plan nobody can form again.
// TestTheHandoffParamsArePinnedToTheGraphVersion fails when the list below or this version changes without the pin beside it.
const handoffGraphVersion = "1.0.0"

// handoffParams is the closed parameter list of a delivery, each with Trust's own fact that fills it (REQ-TRU-010; A1853, A1854, A1884). No owner, queue, priority, clock, amount or text can be added by a
// pack, a model or a caller.
var handoffParams = []plangraphs.ParamSpec{
	{Name: "handoff_ref", Kind: plangraphs.KindFact, Ref: intake.HandoffRefFact},
	{Name: "decision_ref", Kind: plangraphs.KindFact, Ref: intake.HandoffDecisionFact},
	{Name: "reason", Kind: plangraphs.KindFact, Ref: intake.HandoffReasonFact},
	{Name: "unresolved", Kind: plangraphs.KindFact, Ref: intake.HandoffUnresolvedFact},
	{Name: "evidence_refs", Kind: plangraphs.KindFact, Ref: intake.HandoffEvidenceFact},
	{Name: "target_ref", Kind: plangraphs.KindFact, Ref: intake.HandoffTargetFact},
}

// handoffPackGraph is the plan of a pack's declared delivery: one step, the same for every kind of matter. A matter's own graph names what Noema can do about it; a handoff is needed when none of that can
// be done, for a kind of matter with no graph too.
type handoffPackGraph struct{ deliveries []string }

var _ plangraphs.Pack = handoffPackGraph{}

// errOneDelivery is the refusal of a graph for no delivery or for more than one: the one step has one node id, so two steps would make a plan hash and a step index ambiguous (EL P2 on noema#1717).
var errOneDelivery = errors.New("handoff graph: exactly one declared delivery is needed")

func (g handoffPackGraph) ActionGraph(ctx context.Context, intentNode string) (plangraphs.PackGraph, error) {
	if err := ctx.Err(); err != nil {
		return plangraphs.PackGraph{}, err
	}
	if len(g.deliveries) != 1 {
		return plangraphs.PackGraph{}, errOneDelivery
	}
	out := plangraphs.PackGraph{IntentNode: intentNode, GraphVersion: handoffGraphVersion}
	for _, id := range g.deliveries {
		out.Steps = append(out.Steps, plangraphs.PackStep{NodeID: "deliver_handoff", CapabilityID: id, Params: slices.Clone(handoffParams)})
	}
	return out, nil
}

// handoffGraphs answers a request for a declared delivery, and that alone, from the handoff's graph. Every other request, one that names the delivery beside another capability included, goes to the
// matter's own graph as before.
type handoffGraphs struct {
	deliveries    []string
	handoff, next trustport.PlanGraphs
}

var _ trustport.PlanGraphs = handoffGraphs{}

func (g handoffGraphs) Graph(ctx context.Context, r intake.PlanRequest) (trustport.PlanGraph, error) {
	if len(r.Capabilities) == 1 && slices.Contains(g.deliveries, r.Capabilities[0]) {
		return g.handoff.Graph(ctx, r)
	}
	return g.next.Graph(ctx, r)
}

// withHandoffGraph puts the handoff's graph beside the matter's own. Trust and Execution both form the plan through it, or the two plans would not have one hash. A pack that declares no delivery keeps
// the graphs it had.
func withHandoffGraph(next plangraphs.Adapter, deliveries []string) trustport.PlanGraphs {
	if len(deliveries) == 0 {
		return next
	}
	own := next
	own.Pack = handoffPackGraph{deliveries: deliveries}
	return handoffGraphs{deliveries: deliveries, handoff: own, next: next}
}
