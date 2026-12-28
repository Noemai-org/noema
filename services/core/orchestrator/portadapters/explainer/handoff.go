package explainerport

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// HandoffAsker is the optional third face of an Explainer (A1974).
type HandoffAsker interface {
	ExplainsHandoff(ctx context.Context, s explanation.Subject, decisionID string) (bool, error)
}

var _ orchestrator.HandoffExplainer = Port{}

// ExplainsHandoff asks whether the person is told what is known about a handoff on an unclear state. An explainer that cannot be asked answers false.
func (p Port) ExplainsHandoff(ctx context.Context, s orchestrator.Session, decisionID string) (bool, error) {
	if p.Explainer == nil || s.TenantID == "" || s.PrincipalID == "" || decisionID == "" {
		return false, ErrNotUsable
	}
	asker, ok := p.Explainer.(HandoffAsker)
	if !ok {
		return false, nil
	}
	return asker.ExplainsHandoff(ctx, explanation.Subject{TenantID: s.TenantID, PrincipalID: s.PrincipalID}, decisionID)
}
