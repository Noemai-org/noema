package orchestrator

import (
	"context"
	"errors"
	"fmt"
)

// Escalation starts the escalation workflow of a recorded ESCALATE disposition (A827; REQ-TRU-010, REQ-RCV-003). It is optional in Ports: the composition wires it (EL, cmd/core), and a run with
// none ends in ESCALATING as it always did. The orchestrator calls it only after the move to ESCALATING is on the Record, and only for a Trust result whose DecisionID names the
// disposition of the run's own intent (A730, A761).
type Escalation interface {
	// Start starts the workflow once for the request. The workflow id derives from DispositionDecisionID, so a second start for the same decision finds the first and never starts another.
	Start(ctx context.Context, s Session, e EscalationRequest) error
}

// EscalationRequest is what the escalation starts from: the investigation, the recorded ESCALATE decision (the workflow id derives from it) and the intent it was made on.
type EscalationRequest struct {
	InvestigationID       string
	DispositionDecisionID string
	IntentRef             string
}

// ErrEscalationNotOwn is returned when the Trust result of an ESCALATE does not name the run's own intent, or has no usable decision id: nothing is started.
var ErrEscalationNotOwn = errors.New("orchestrator: the ESCALATE decision does not name this run's own intent")

// WithEscalation sets the Escalation port of the runner and returns the runner (A827). Nil, the default, starts nothing.
func (r *Runner) WithEscalation(e Escalation) *Runner {
	r.esc = e
	return r
}

// startEscalation is called after the run ended in ESCALATING.
func (u *run) startEscalation(intentRef string, d Decision) error {
	if u.r.esc == nil {
		return nil
	}
	if !plainID(d.ID) || d.IntentRef == "" || d.IntentRef != intentRef {
		return ErrEscalationNotOwn
	}
	if err := u.r.esc.Start(u.ctx, u.s, EscalationRequest{InvestigationID: u.inv.ID, DispositionDecisionID: d.ID, IntentRef: d.IntentRef}); err != nil {
		return fmt.Errorf("orchestrator: start the escalation: %w", err)
	}
	return nil
}
