package recorder

import (
	"context"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// plan_created.go writes the PLAN_CREATED event of an ALLOW that has write steps (PLN-03; REQ-PLN-001, REQ-AG-003, REQ-AUD-002; A1956; record-event 4.14). The event says which plan the
// decision admitted, by the hash its grants carry, and which declared edges of the pack's action graph admitted each step. plan.v1 and its hash are unchanged.

const eventPlanCreated = "PLAN_CREATED"

// The shapes of the contract (common.v1): the generated types do not check them.
var (
	planIDRe       = regexp.MustCompile(`\Apln_[0-9A-Za-z]{2,32}\z`)
	planNodeRe     = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)
	planPackIDRe   = regexp.MustCompile(`\A(?:[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)\z`)
	planGraphVerRe = regexp.MustCompile(`\A(?:[0-9]+\.[0-9]+\.[0-9]+)\z`)
)

// PlanCreated is the plan of a decision as the planner built it: the graph, the node of each step in step order, and the edges that admitted the steps.
type PlanCreated struct {
	GraphID      string // optional: the pack's id of the graph
	GraphVersion string
	IntentNode   string
	Nodes        []string
	Edges        []PlanEdge
}

// PlanEdge is one declared edge that admitted a step: the step's node, Node, depends on DependsOn.
type PlanEdge struct {
	Step      int
	DependsOn string
	Node      string
}

// checkPlanCreated refuses, before anything is written, a plan that is not the plan of the steps to grant: a decision with no step that carries one, a node list that is not one node for each
// step in order, steps of more than one plan hash, and an edge that names no step, goes into another node than its step's, starts where it ends or repeats. A name that is not in
// the contract's form is refused too.
func checkPlanCreated(r Request) error {
	p := r.PlanCreated
	if p == nil {
		return nil
	}
	if len(r.Steps) == 0 || len(p.Nodes) != len(r.Steps) {
		return fmt.Errorf("%w: a recorded plan has one node for each write step of an ALLOW", ErrRequest)
	}
	if !planGraphVerRe.MatchString(p.GraphVersion) || !planPackIDRe.MatchString(p.IntentNode) || (p.GraphID != "" && !planPackIDRe.MatchString(p.GraphID)) {
		return fmt.Errorf("%w: a recorded plan names its graph version and its intent node", ErrRequest)
	}
	for i, s := range r.Steps {
		if !planNodeRe.MatchString(p.Nodes[i]) || s.PlanStep != int64(i) || s.PlanHash != r.Steps[0].PlanHash {
			return fmt.Errorf("%w: the steps are not the named steps of one plan, in order", ErrRequest)
		}
	}
	seen := make(map[PlanEdge]bool, len(p.Edges))
	for _, e := range p.Edges {
		if seen[e] || !planNodeRe.MatchString(e.DependsOn) || e.Step < 0 || e.Step >= len(p.Nodes) || e.Node != p.Nodes[e.Step] || e.DependsOn == e.Node {
			return fmt.Errorf("%w: an admitting edge does not lead to its step, once", ErrRequest)
		}
		seen[e] = true
	}
	return nil
}

// appendPlanCreated appends the event in the decision's own transaction, after DECISION_MADE and before the first GRANT_ISSUED, as Trust (PERD 32.2). If the append fails the caller rolls
// back, so no grant exists without the plan it belongs to (EC-E16). A decision that carries no plan writes none.
func (w *Writer) appendPlanCreated(ctx context.Context, tx pgx.Tx, r Request, decisionID string) error {
	if r.PlanCreated == nil || eventPlanCreated != "" { // the red commit: nothing is written yet
		return nil
	}
	planID, err := w.IDs.ID("pln")
	if err != nil || !planIDRe.MatchString(planID) {
		return fmt.Errorf("%w: plan id: %v", ErrRequest, err)
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: eventPlanCreated,
		SchemaVersion: "4.14", ObjectRef: planID, Payload: planCreatedPayload(r, planID, decisionID)}); err != nil {
		return fmt.Errorf("%sappend %s: %w", errPrefix, eventPlanCreated, err)
	}
	return nil
}

// planCreatedPayload is the event's payload in the contract's own type. It carries no parameter of a step. checkPlanCreated has checked the shapes.
func planCreatedPayload(r Request, planID, decisionID string) contracts.RecordEventV4PlanCreatedPayload {
	p := r.PlanCreated
	edges := make([]contracts.RecordEventV4PlanCreatedPayloadAdmittingEdgesItem, 0, len(p.Edges))
	for _, e := range p.Edges {
		edges = append(edges, contracts.RecordEventV4PlanCreatedPayloadAdmittingEdgesItem{StepIndex: int64(e.Step), FromNode: contracts.CommonV1SlotName(e.DependsOn), ToNode: contracts.CommonV1SlotName(e.Node)})
	}
	doc := contracts.RecordEventV4PlanCreatedPayload{PlanId: contracts.CommonV1PlanId(planID), DecisionId: contracts.CommonV1DecisionId(decisionID), PlanHash: r.Steps[0].PlanHash,
		GraphVersion: contracts.CommonV1Semver(p.GraphVersion), IntentNode: contracts.CommonV1PackId(p.IntentNode), AdmittingEdges: &edges}
	if p.GraphID != "" {
		id := contracts.CommonV1PackId(p.GraphID)
		doc.GraphId = &id
	}
	for i, s := range r.Steps {
		doc.Steps = append(doc.Steps, contracts.RecordEventV4PlanCreatedPayloadStepsItem{Step: int64(i), NodeId: contracts.CommonV1SlotName(p.Nodes[i]), CapabilityId: contracts.CommonV1PackId(s.CapabilityID)})
	}
	return doc
}
