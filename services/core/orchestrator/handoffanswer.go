package orchestrator

import (
	"context"
	"errors"
	"fmt"
)

// HandoffExplainer is the optional third face of an Explainer (A1974): whether the decision is a handoff on an unclear state that the person is told about. An Explainer without it explains no handoff.
type HandoffExplainer interface {
	ExplainsHandoff(ctx context.Context, s Session, decisionID string) (bool, error)
}

// ErrHandoffNotOwn is returned when the Trust result of an ESCALATE does not name the run's own intent, or has no usable decision id: there is no recorded handoff to speak of, so the person is told nothing.
var ErrHandoffNotOwn = errors.New("orchestrator: the ESCALATE decision does not name this run's own intent")

// ownHandoff refuses an ESCALATE that is not this run's own (REQ-TRU-010, INV-12): the decision is what puts the handoff on the Record, and it must be a recorded one of the run's own intent.
func ownHandoff(intentRef string, d Decision) error {
	if !plainID(d.ID) || d.IntentRef == "" || d.IntentRef != intentRef {
		return ErrHandoffNotOwn
	}
	return nil
}

// handedOff is an ESCALATE after the move to ESCALATING is on the Record: the handoff is on the Record already (Trust writes it with the decision) and people take it up in the console (A2043,
// A2309), so nothing is started here. The person is told what is known when the state is one of the unclear ones. A text is not a delivered handoff, and one that cannot be given never undoes the
// handoff: the error is reported.
func (u *run) handedOff(intentRef string, d Decision) (Result, error) {
	if err := ownHandoff(intentRef, d); err != nil {
		return u.result(""), err
	}
	text, err := u.explainHandoff(d)
	if err != nil {
		return u.result(""), err
	}
	return u.result(text), nil
}

func (u *run) explainHandoff(d Decision) (string, error) {
	x, ok := u.r.p.Explainer.(HandoffExplainer)
	if !ok || d.ID == "" {
		return "", nil
	}
	yes, err := x.ExplainsHandoff(u.ctx, u.s, d.ID)
	if err != nil {
		return "", fmt.Errorf("orchestrator: explain handoff: %w", err)
	}
	if !yes {
		return "", nil
	}
	ex, err := u.r.p.Explainer.Explain(u.ctx, u.s, d.ID)
	if err != nil {
		return "", fmt.Errorf("orchestrator: explain: %w", err)
	}
	return ex.Text, nil // a blocked explanation is on the Record and has no text
}
