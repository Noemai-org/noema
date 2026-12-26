package controller

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The tier gate of a governed write, and of any other step whose capability declares a minimum tier (EXE-16, A1071) (EXE-15; REQ-EXE-010, REQ-OPS-006; INV-03, INV-33, INV-34; A884, A953, A1024). It is read at bind (E5) and again at E7. The rule is connector.Gate; this file
// holds only what the Controller adds to it: where the qualification comes from, what the write needs, and the capability's minimum tier.

// errTierUnbound marks a governed step the runtime cannot bind to a connector qualification: no Qualifier, or a connector, command or minimum tier that is empty or not one the contract names. It is
// refused at bind before any read.
var errTierUnbound = errors.New(errPrefix + "the step has no connector qualification to bind to")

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

// tiered says whether the step goes through the tier gate: every governed write, and every step that declares a minimum tier.
func (s PlanStep) tiered() bool { return s.GovernedWrite || s.MinConnectorTier != "" }

// tierVerdict is the gate's answer for a governed step. A write that follows a recorded approval (the grant carries the confirmation Trust spent, decision-grant confirmation_event_id) needs tier
// B or better; any other write needs tier A. A qualification below the capability's minimum tier is refused whatever the approval says, and a CONFIRM that could never be satisfied is not
// offered: a connector worse than the minimum hands off. A step that is no governed write has no financial or access consequence, so INV-34 asks no approval of it: its declared minimum decides, and tier C never
// dispatches. The error is errTierUnbound or the Qualifier's own read error.
func (c *Controller) tierVerdict(ctx context.Context, tenantID string, g Grant, s PlanStep) (connector.Verdict, error) {
	v, _, err := c.tierGate(ctx, tenantID, g, s)
	return v, err
}

// TierCheck is what the tier gate asks of a step's connector: the connector and the command of the bound plan, the capability's minimum tier, the need the write has, and whether it corrects an effect. It
// is made once for a run of the protocol (tierCheck), so bind, E7 and the spend ask the same question of the same connector.
type TierCheck struct {
	ConnectorRef, Command string
	Min                   connector.Tier
	Need                  connector.Need
	Correction            bool
}

// tierCheck is the check of a step that goes through the tier gate.
func tierCheck(g Grant, s PlanStep) TierCheck {
	need := connector.NeedAutonomous
	if g.ConfirmationEventID != nil && *g.ConfirmationEventID != "" || !s.GovernedWrite {
		need = connector.NeedApproved
	}
	return TierCheck{ConnectorRef: s.ConnectorRef, Command: s.ConnectorCommand, Min: connector.Tier(s.MinConnectorTier), Need: need, Correction: s.Correction}
}

// Judge is the gate's answer for one qualification as read, and what the gate read beside it (A1662): the need it judged (the mode), the tier of the qualification and whether that qualification was
// unexpired at now. They are the gate's inputs, never recomputed and never a default: with no qualification, Current is false and Tier empty.
func (t TierCheck) Judge(q *connector.Qualification, now time.Time) (connector.Verdict, DispatchFacts) {
	facts := DispatchFacts{Mode: string(t.Need), Correction: t.Correction}
	if q != nil {
		facts.QualifiedTier, facts.QualificationCurrent = string(q.Tier), now.Before(q.ExpiresAt)
	}
	if tierRank(t.Min) < 0 {
		return connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonUnknownTier}, facts // no minimum is ever a default (AGENT-16)
	}
	v := connector.Gate(t.Need, q, now)
	if (v.Action == connector.ActionDispatch || v.Action == connector.ActionConfirm) && tierRank(q.Tier) > tierRank(t.Min) {
		return connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}, facts
	}
	return v, facts
}

// tierGate reads the step's qualification and judges it.
func (c *Controller) tierGate(ctx context.Context, tenantID string, g Grant, s PlanStep) (connector.Verdict, DispatchFacts, error) {
	if c.Quals == nil || s.ConnectorRef == "" || s.ConnectorCommand == "" || tierRank(connector.Tier(s.MinConnectorTier)) < 0 {
		return connector.Verdict{}, DispatchFacts{}, errTierUnbound
	}
	q, err := c.Quals.Qualification(ctx, tenantID, s.ConnectorRef, s.ConnectorCommand)
	if err != nil {
		return connector.Verdict{}, DispatchFacts{}, err
	}
	v, facts := tierCheck(g, s).Judge(q, c.Clock.Now())
	return v, facts, nil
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
