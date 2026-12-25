package rowreader

import (
	"context"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

var _ explanation.UnreadRefusal = (*Source)(nil)

// nothingReadSQL says whether the investigation has no evidence row and no sealed snapshot. The Evidence Layer stores a row in the transaction of each EVIDENCE_READ event, so the rows are what the
// Record says. An evidence row names an investigation and no decision, so a read of any earlier turn counts: it cannot be shown that this decision did not rest on it.
const nothingReadSQL = `SELECT NOT EXISTS (SELECT 1 FROM evidence_item WHERE tenant_id = $1 AND correlation_id = $2)
	AND NOT EXISTS (SELECT 1 FROM context_snapshot WHERE tenant_id = $1 AND correlation_id = $2)`

// RefusedUnread reports whether the stored decision is a REJECT for which nothing was read (OUT-04, A2157; REQ-EXP-003, INV-13). It is read from the rows of the caller's tenant each time: no caller and no
// configuration can say it. A read that fails is an error, never a yes.
func (s *Source) RefusedUnread(ctx context.Context, sub explanation.Subject, decisionID string) (bool, error) {
	if s == nil {
		return false, ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return false, ErrBadRequest
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return false, passThrough(err)
	}
	if rows.DecisionID != decisionID {
		return false, ErrMismatch
	}
	return rows.DecisionOutcome == string(contracts.EnumsV1DecisionOutcomeREJECT) && rows.NothingRead, nil
}
