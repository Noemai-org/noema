package controller

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The tier gate of a governed write (EXE-15; REQ-EXE-010, REQ-OPS-006; INV-03, INV-33, INV-34; A884, A953, A1024). It is read at bind (E5) and again at E7. The rule is connector.Gate; this file
// holds only what the Controller adds to it: where the qualification comes from, what the write needs, and the capability's minimum tier.

// errTierUnbound marks a governed step the runtime cannot bind to a connector qualification: no Qualifier, or a connector, command or minimum tier that is empty or not one the contract names. It is
// refused at bind before any read.
var errTierUnbound = errors.New(errPrefix + "the governed step has no connector qualification to bind to")

// The reasons of the two refusal paths, codes of errors.v4 (record-event.v4 minor 4.5, A1154, A1182; no new code is added). Every refusal of the gate is the connector's tier not allowing the write, whatever
// the gate's own word for it (tier C, a tier below the minimum, a missing, an expired or an unknown qualification), so one code names it; a fact that changed at E7 is a stale evidence set.
const (
	tierRefusalCode = string(contracts.ErrorsV4ErrorCodeCONNECTORTIERINSUFFICIENT)
	changedFactCode = string(contracts.ErrorsV4ErrorCodeEVIDENCESTALE)
)

// tierOrder lists the tiers from the best to the worst: a tier's rank is its place in it, so no number is written in decision code (REQ-OPS-003). A tier it does not list has no rank.
var tierOrder = []connector.Tier{connector.TierA, connector.TierB, connector.TierC}

func tierRank(t connector.Tier) int {
	for i, o := range tierOrder {
		if o == t {
			return i
		}
	}
	return -1
}

// tierVerdict is the gate's answer for a governed step. A write that follows a recorded approval (the grant carries the confirmation Trust spent, decision-grant confirmation_event_id) needs tier
// B or better; any other write needs tier A. A qualification below the capability's minimum tier is refused whatever the approval says, and a CONFIRM that could never be satisfied is not
// offered: a connector worse than the minimum hands off. The error is errTierUnbound or the Qualifier's own read error.
func (c *Controller) tierVerdict(ctx context.Context, tenantID string, g Grant, s PlanStep) (connector.Verdict, error) {
	v, _, err := c.tierGate(ctx, tenantID, g, s)
	return v, err
}

// tierGate is tierVerdict with what the gate read beside its answer (A1662): the need it judged (the mode), the tier of the qualification it read and whether that qualification was unexpired at the gate's
// own clock reading. E7 hands these to the spend, which records them on EFFECT_SLOT_DISPATCHED (record-event.v4 minor 4.6): they are the gate's inputs as read, never recomputed and never a default.
// The facts are zero when the gate could not read a qualification (an error, or none: Current is then false and Tier empty).
func (c *Controller) tierGate(ctx context.Context, tenantID string, g Grant, s PlanStep) (connector.Verdict, DispatchFacts, error) {
	if !s.GovernedWrite {
		v, err := c.handoffGate(ctx, tenantID, s)
		return v, DispatchFacts{}, err
	}
	min := connector.Tier(s.MinConnectorTier)
	if c.Quals == nil || s.ConnectorRef == "" || s.ConnectorCommand == "" || tierRank(min) < 0 {
		return connector.Verdict{}, DispatchFacts{}, errTierUnbound
	}
	q, err := c.Quals.Qualification(ctx, tenantID, s.ConnectorRef, s.ConnectorCommand)
	if err != nil {
		return connector.Verdict{}, DispatchFacts{}, err
	}
	need := connector.NeedAutonomous
	if g.ConfirmationEventID != nil && *g.ConfirmationEventID != "" {
		need = connector.NeedApproved
	}
	now := c.Clock.Now()
	facts := DispatchFacts{Mode: string(need), Correction: s.Correction}
	if q != nil {
		facts.QualifiedTier, facts.QualificationCurrent = string(q.Tier), now.Before(q.ExpiresAt)
	}
	v := connector.Gate(need, q, now)
	if (v.Action == connector.ActionDispatch || v.Action == connector.ActionConfirm) && tierRank(q.Tier) > tierRank(min) {
		return connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}, facts, nil
	}
	return v, facts, nil
}

// qualified says whether the step needs a connector qualification: a governed write, a step the core determined to be a handoff, or any step that carries the handoff command, so leaving the label
// off escapes nothing. Every other step is not gated.
func (s PlanStep) qualified() bool {
	return s.GovernedWrite || s.Handoff || s.ConnectorCommand == connector.HandoffCommand
}

// handoffGate is the gate of a handoff step that is not a governed write (EXE-18, A1889, A1890). The label asks for this check and grants nothing: the send rests on the signed record of the step's
// own connector and the handoff command. A step labelled a handoff with any other command has nothing to rest on and is refused before a read.
func (c *Controller) handoffGate(ctx context.Context, tenantID string, s PlanStep) (connector.Verdict, error) {
	if c.Quals == nil || s.ConnectorRef == "" || s.ConnectorCommand != connector.HandoffCommand {
		return connector.Verdict{}, errTierUnbound
	}
	q, err := c.Quals.Qualification(ctx, tenantID, s.ConnectorRef, s.ConnectorCommand)
	if err != nil {
		return connector.Verdict{}, err
	}
	return connector.GateHandoff(q, c.Clock.Now()), nil
}

// voidTier voids the grant for a tier refusal and carries the verdict in the Outcome. The grant store's void is the RecoveryRequest to Trust: a refused grant is never retried (AGENT-08).
func (c *Controller) voidTier(ctx context.Context, g Grant, reason VoidReason, v connector.Verdict, refusal *Refusal) (Outcome, error) {
	out, err := c.voidWith(ctx, g, reason, refusal)
	if err != nil {
		return Outcome{}, err
	}
	out.Connector = v
	return out, nil
}

// firstFact is the name of the first fact kind that changed: the member changed_fact of REVALIDATION_FAILED (A1193(c), A1207 (5)). It is the first changed fact in the order the pack declares the
// capability's revalidation reads; a changed fact the pack does not declare comes after the declared ones, in the order the revalidator found them, so the same change names the same fact. The empty
// string is no member.
func firstFact(declared, changed []string) string {
	for _, name := range declared {
		for _, c := range changed {
			if c == name {
				return name
			}
		}
	}
	if len(changed) == 0 {
		return ""
	}
	return changed[0]
}
