package orchestrator

import "context"

// FailureDecider is Trust's face for an action whose evaluation kept failing (A2315, OD-P-326; REQ-TRU-010; INV-01): PERD 28.2 enters ESCALATING through a decision of Trust, so the orchestrator asks for one and
// decides nothing itself. The answer is a recorded ESCALATE with no grant, or an error; asked again under the same turn (WithTurnID) it is the same decision.
type FailureDecider interface {
	DecideFailed(ctx context.Context, s Session, intentRef string) (Decision, error)
}
