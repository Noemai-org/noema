package explanation

import (
	"context"
	"fmt"
)

// HandoffFacts is the optional third face of a FactsSource (A1974): whether a recorded decision is a handoff on an unclear state that the person is told about. A source without it explains no handoff.
type HandoffFacts interface {
	ExplainsHandoff(ctx context.Context, s Subject, decisionID string) (bool, error)
}

// ExplainsHandoff reports whether the person is told what is known when the decision hands the matter to a person. A facts source that cannot say gives false and no error.
func (e *Explainer) ExplainsHandoff(ctx context.Context, s Subject, decisionID string) (bool, error) {
	switch {
	case e == nil:
		return false, fmt.Errorf("%w: no explainer", ErrNotWired)
	case s.TenantID == "" || s.PrincipalID == "":
		return false, ErrNoSubject
	case !decisionRe.MatchString(decisionID):
		return false, ErrBadDecision
	}
	src, ok := e.c.Facts.(HandoffFacts)
	if !ok {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, e.c.Timeout)
	defer cancel()
	yes, err := src.ExplainsHandoff(ctx, s, decisionID)
	if err != nil {
		return false, fmt.Errorf("explanation: handoff facts: %w", err)
	}
	return yes, nil
}
