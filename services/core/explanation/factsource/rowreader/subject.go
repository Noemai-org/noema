package rowreader

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.SubjectRef = (*Source)(nil)

// SubjectOf is the resource the facts of a decision are about: the resolved subject of its admitted intent, which is also what `movement` reads them for, or empty when the intent resolved none (SoT 38.3;
// REQ-AUD-002). It is read from the rows of the caller's tenant each time, and a decision's intent never changes, so it is the subject the facts were built from.
func (s *Source) SubjectOf(ctx context.Context, sub explanation.Subject, decisionID string) (string, error) {
	if s == nil {
		return "", ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return "", ErrBadRequest
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return "", passThrough(err)
	}
	if rows.DecisionID != decisionID {
		return "", ErrMismatch
	}
	return rows.SubjectRef, nil
}
