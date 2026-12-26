package trustport

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// failedEvaluator is the intake's answer to an evaluation that kept failing (trust/intake.Service.EscalateFailed).
type failedEvaluator interface {
	EscalateFailed(ctx context.Context, r intake.Request) (intake.Result, error)
}

var _ orchestrator.FailureDecider = Port{}

// DecideFailed asks Trust for its decision on an action whose evaluation kept failing (A2315). The identity is the session's and the correlation the stored intent's, as for Decide (INV-12), and the turn of ctx keys the
// decision. Only a recorded ESCALATE with no grant is an answer: anything else is an error, so the caller claims nothing (EC-E16, INV-03).
func (p Port) DecideFailed(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.Decision, error) {
	if err := p.usable(); err != nil {
		return orchestrator.Decision{}, err
	}
	ev, ok := p.Evaluator.(failedEvaluator)
	if !ok {
		return orchestrator.Decision{}, ErrConfig
	}
	if s.TenantID == "" || s.PrincipalID == "" {
		return orchestrator.Decision{}, ErrSession
	}
	intentID, version, err := contracts.ParseIntentRef(intentRef)
	if err != nil {
		return orchestrator.Decision{}, fmt.Errorf("%w: the reference is not int_<id>@<version>", ErrIntentRef)
	}
	stored, err := p.Intents.Get(ctx, s.TenantID, intentID, version)
	if err != nil {
		return orchestrator.Decision{}, fmt.Errorf("trustport: read the intent: %w", err)
	}
	res, err := ev.EscalateFailed(ctx, intake.Request{Session: intake.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: s.Role}, CorrelationID: stored.CorrelationID, IntentRef: intentRef,
		TurnID: orchestrator.TurnIDFrom(ctx)})
	if err != nil {
		return orchestrator.Decision{}, fmt.Errorf("trustport: decide the failed evaluation: %w", err)
	}
	outcome, err := OutcomeOf(res.Decision.Outcome())
	if err != nil {
		return orchestrator.Decision{}, err
	}
	if outcome != contracts.EnumsV1DecisionOutcomeESCALATE || res.DecisionID == "" || len(res.GrantIDs) != 0 {
		if p.Stopped != nil {
			p.Stopped(string(outcome), stoppedAt(res), reasonCodes(res.Decision), res.FailedError)
		}
		return orchestrator.Decision{}, fmt.Errorf("%w: a %s and not a recorded handoff for a failed evaluation", ErrBadAnswer, outcome)
	}
	return orchestrator.Decision{ID: res.DecisionID, Outcome: outcome, IntentRef: intentRef, ReasonCodes: reasonCodes(res.Decision)}, nil
}
