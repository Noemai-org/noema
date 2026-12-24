package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// unclearStates are the five states in which nobody can say what happened, by the names they are stored under (A1974): the matter is handed to a person and the person who asked gets the pack's text.
func unclearStates() map[string]bool {
	out := map[string]bool{}
	for _, c := range []reconcile.Classification{reconcile.ExecutionOutcomeUnknown, reconcile.ContradictoryState, reconcile.PossibleDuplicate, reconcile.InsufficientEvidence, reconcile.EventOrderUncertain} {
		out[c.StoredName()] = true
	}
	return out
}

var (
	_ explanation.HandoffFacts = routedFacts(nil)
)

// ExplainsHandoff routes the question to that tenant's own Explainer (A1974).
func (t tenantExplainer) ExplainsHandoff(ctx context.Context, s explanation.Subject, decisionID string) (bool, error) {
	ex, ok := t[s.TenantID]
	if !ok {
		return false, errNoExplainerLogin
	}
	return ex.ExplainsHandoff(ctx, s, decisionID)
}

// ExplainsHandoff asks the configured pack's source, which owns the no-write outcome, as ExplainsReject does.
func (r routedFacts) ExplainsHandoff(ctx context.Context, s explanation.Subject, decisionID string) (bool, error) {
	if len(r) == 0 {
		return false, nil
	}
	asker, ok := r[0].(explanation.HandoffFacts)
	if !ok {
		return false, nil
	}
	return asker.ExplainsHandoff(ctx, s, decisionID)
}
