package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// ErrRequest is returned, with nothing read, for a reader request that is not well formed.
var ErrRequest = errors.New(errPrefix + "the request is not well formed")

var verdictCorrelationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`) // the correlation pattern of common.v1 (the same as outcome/postremedy)

// VerdictsByCorrelation returns the verdicts Outcome stored for one correlation of the tenant, oldest first (A1181, A1156). The tenant is in the WHERE and the login is the tenant's own, with row
// security forced, so a row of another tenant is never read; a correlation with no verdict is an empty list, not an error. It reads only: nothing is written and no verdict is made here. A verdict is
// returned as it was stored (id, receipt, verdict, reason); nothing in it is re-derived.
func (s *Store) VerdictsByCorrelation(ctx context.Context, tenantID, correlationID string) ([]verifier.Found, error) {
	if err := needDeadline(ctx); err != nil {
		return nil, err
	}
	if !chain.ValidTenantID(tenantID) || !verdictCorrelationRe.MatchString(correlationID) {
		return nil, ErrRequest
	}
	rows, err := s.Pool.Query(ctx, `SELECT verdict_id, receipt_id, verdict, reason FROM outcome_verdict WHERE tenant_id = $1 AND correlation_id = $2 ORDER BY verified_at, verdict_id`, tenantID, correlationID)
	if err != nil {
		return nil, fmt.Errorf("%sread the verdicts of a correlation: %w", errPrefix, err)
	}
	defer rows.Close()
	var out []verifier.Found
	for rows.Next() {
		var f verifier.Found
		var verdict, reason string
		if err := rows.Scan(&f.VerdictID, &f.ReceiptID, &verdict, &reason); err != nil {
			return nil, fmt.Errorf("%sread a verdict: %w", errPrefix, err)
		}
		f.Verdict, f.Reason = verifier.Verdict(verdict), verifier.Reason(reason)
		out = append(out, f)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%sread the verdicts of a correlation: %w", errPrefix, err)
	}
	return out, nil
}
