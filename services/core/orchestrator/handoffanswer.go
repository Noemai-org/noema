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

// handedOff is an ESCALATE after the move to ESCALATING is on the Record: the handoff starts, and then the person is told what is known when the state is one of the unclear ones. The state does not
// change: a text is not a delivered handoff, and a text that cannot be given never stops or undoes the handoff. Both errors are reported.
func (u *run) handedOff(intentRef string, d Decision) (Result, error) {
	started := u.startEscalation(intentRef, d)
	if errors.Is(started, ErrEscalationNotOwn) {
		return u.result(""), started // a decision that is not this run's own is not told either
	}
	text, told := u.explainHandoff(d)
	switch {
	case told == nil:
		return u.result(text), started
	case started == nil:
		return u.result(""), told
	}
	return u.result(""), errors.Join(started, told)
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
	_ = ex
	return "", nil // not built yet (A1974) // a blocked explanation is on the Record and has no text
}
