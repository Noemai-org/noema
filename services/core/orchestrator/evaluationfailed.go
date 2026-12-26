package orchestrator

import "context"

// FailureDecider is Trust's face for an action whose evaluation kept failing (A2315, OD-P-326; REQ-TRU-010; INV-01): PERD 28.2 enters ESCALATING through a decision of Trust, so the orchestrator asks for one and
// decides nothing itself. The answer is a recorded ESCALATE with no grant, or an error; asked again under the same turn (WithTurnID) it is the same decision.
type FailureDecider interface {
	DecideFailed(ctx context.Context, s Session, intentRef string) (Decision, error)
}

// StartHandoff starts the handoff of a decision that took inv to ESCALATING outside a run, through the same port and queue as the handoff of any ESCALATE (A2315; REQ-TRU-010, INV-03). grantID is the grant Trust already
// issued for its first write, when a process stopped before the start; empty asks Trust. The workflow is one for each decision, so a second start finds the first.
func (w *WriteRunner) StartHandoff(ctx context.Context, s Session, inv Investigation, d Decision, grantID string) error {
	u := &run{ctx: ctx, r: w.Runner, s: s, inv: inv}
	return u.startHandoffWith(d.IntentRef, d, grantID)
}
