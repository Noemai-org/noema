package rowreader

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// explainableHandoff is an ESCALATE decision with no grant of its own on evidence sealed in one of the configured unclear states (A1974). Its text says what is not known; it names no outcome of a write.
func (s *Source) explainableHandoff(rows Rows) bool {
	if rows.DecisionOutcome != string(contracts.EnumsV1DecisionOutcomeESCALATE) || !s.cfg.ExplainsHandoffs[rows.Classification] {
		return false
	}
	for _, e := range rows.Executions {
		if e.OwnGrant {
			return false
		}
	}
	return true
}

// ExplainsHandoff reports whether the decision is a handoff whose unclear state the person is told about (A1974). A read that fails is an error, never a guess.
func (s *Source) ExplainsHandoff(ctx context.Context, sub explanation.Subject, decisionID string) (bool, error) {
	if s == nil {
		return false, ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return false, ErrBadRequest
	}
	if len(s.cfg.ExplainsHandoffs) == 0 {
		return false, nil
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return false, passThrough(err)
	}
	_ = rows
	return false, nil // not built yet (A1974)
}
