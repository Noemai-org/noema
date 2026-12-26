package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

// Escalation starts the escalation workflow of a recorded ESCALATE disposition (A827; REQ-TRU-010, REQ-RCV-003). It is optional in Ports: the composition wires it (EL, cmd/core), and a run with
// none ends in ESCALATING as it always did. The orchestrator calls it only after the move to ESCALATING is on the Record, and only for a Trust result whose DecisionID names the
// disposition of the run's own intent (A730, A761).
type Escalation interface {
	// Start starts the workflow once for the request. The workflow id derives from DispositionDecisionID, so a second start for the same decision finds the first and never starts another.
	Start(ctx context.Context, s Session, e EscalationRequest) error
}

// EscalationRequest is what the escalation starts from: the investigation, the recorded ESCALATE decision (the workflow id derives from it), the intent it was made on and the queue the
// escalation case goes to. The queue is the pack's (A891, A644, A660): the orchestrator passes it along with the decision id and picks nothing itself.
type EscalationRequest struct {
	InvestigationID       string
	DispositionDecisionID string
	IntentRef             string
	Queue                 string
	// CreateGrantID is the grant Trust already issued for the first write of this very decision, for a start that a stopped process owes (A2315); empty asks Trust.
	CreateGrantID string
}

// EscalationQueues names the queue of a decision's escalation case from the pack's priority routing (A891). The composition wires it over the loaded pack; this package holds no queue name.
// It is called only for a decision the run owns and only after the move to ESCALATING is on the Record.
type EscalationQueues interface {
	QueueFor(ctx context.Context, s Session, decisionID string) (string, error)
}

// ErrEscalationNoQueue is returned when no queue port is wired or the pack gave no usable queue name (one of the pack's own shape, an upper-case word of 1 to 64 characters): nothing is started.
var ErrEscalationNoQueue = errors.New("orchestrator: the escalation has no queue from the pack")

var queueName = regexp.MustCompile(`\A[A-Z][A-Z0-9_]{0,63}\z`)

// ErrEscalationNotOwn is returned when the Trust result of an ESCALATE does not name the run's own intent, or has no usable decision id: nothing is started.
var ErrEscalationNotOwn = errors.New("orchestrator: the ESCALATE decision does not name this run's own intent")

// notOwn says whether a handoff was not started because the decision is not this run's own.
func notOwn(err error) bool { return errors.Is(err, ErrEscalationNotOwn) }

// WithEscalation sets the Escalation port of the runner and returns the runner (A827). Nil, the default, starts nothing.
func (r *Runner) WithEscalation(e Escalation) *Runner {
	r.esc = e
	return r
}

// WithEscalationQueues sets the queue port of the runner and returns the runner (A891). Without it an escalation is never started: an escalation case needs the pack's queue.
func (r *Runner) WithEscalationQueues(q EscalationQueues) *Runner {
	r.escQueues = q
	return r
}

// startHandoff is called after the run ended in ESCALATING.
func (u *run) startHandoff(intentRef string, d Decision) error {
	return u.startHandoffWith(intentRef, d, "")
}

// startHandoffWith is startHandoff with the grant that Trust already issued for the first write, if any.
func (u *run) startHandoffWith(intentRef string, d Decision, grantID string) error {
	if d.Governed {
		return nil // A1405: an ESCALATE of the governed gate is a Record-only handoff, whatever clock the profile has: the decision and ESCALATING on the Record are the handoff record
	}
	if u.r.esc == nil {
		return nil
	}
	if !plainID(d.ID) || d.IntentRef == "" || d.IntentRef != intentRef {
		return ErrEscalationNotOwn
	}
	if u.r.escQueues == nil {
		return ErrEscalationNoQueue
	}
	queue, err := u.r.escQueues.QueueFor(u.ctx, u.s, d.ID)
	if err != nil {
		return fmt.Errorf("orchestrator: the escalation queue: %w", err)
	}
	if !queueName.MatchString(queue) {
		return ErrEscalationNoQueue
	}
	if err := u.r.esc.Start(u.ctx, u.s, EscalationRequest{InvestigationID: u.inv.ID, DispositionDecisionID: d.ID, IntentRef: d.IntentRef, Queue: queue, CreateGrantID: grantID}); err != nil {
		return fmt.Errorf("orchestrator: start the escalation: %w", err)
	}
	return nil
}
