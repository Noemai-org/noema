package controller

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/connector"
)

// The tier gate of a governed write (EXE-15; REQ-EXE-010, REQ-OPS-006; INV-03, INV-33, INV-34; A884, A953, A1024). It is read at bind (E5) and again at E7. The rule is connector.Gate; this file
// holds only what the Controller adds to it: where the qualification comes from, what the write needs, and the capability's minimum tier.

// errTierUnbound marks a governed step the runtime cannot bind to a connector qualification: no Qualifier, or a connector, command or minimum tier that is empty or not one the contract names. It is
// refused at bind before any read.
var errTierUnbound = errors.New(errPrefix + "the governed step has no connector qualification to bind to")

// tierFactPrefix begins the Detail of the REVALIDATION_FAILED event of a tier refusal at E7: the fact that changed is the connector's tier, and the reason follows.
const tierFactPrefix = "connector_tier:"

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
	min := connector.Tier(s.MinConnectorTier)
	if c.Quals == nil || s.ConnectorRef == "" || s.ConnectorCommand == "" || tierRank(min) < 0 {
		return connector.Verdict{}, errTierUnbound
	}
	q, err := c.Quals.Qualification(ctx, tenantID, s.ConnectorRef, s.ConnectorCommand)
	if err != nil {
		return connector.Verdict{}, err
	}
	need := connector.NeedAutonomous
	if g.ConfirmationEventID != nil && *g.ConfirmationEventID != "" {
		need = connector.NeedApproved
	}
	v := connector.Gate(need, q, c.Clock.Now())
	if (v.Action == connector.ActionDispatch || v.Action == connector.ActionConfirm) && tierRank(q.Tier) > tierRank(min) {
		return connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}, nil
	}
	return v, nil
}

// voidTier voids the grant for a tier refusal and carries the verdict in the Outcome. The grant store's void is the RecoveryRequest to Trust: a refused grant is never retried (AGENT-08).
func (c *Controller) voidTier(ctx context.Context, g Grant, reason VoidReason, v connector.Verdict) (Outcome, error) {
	out, err := c.void(ctx, g, reason)
	if err != nil {
		return Outcome{}, err
	}
	out.Connector = v
	return out, nil
}
