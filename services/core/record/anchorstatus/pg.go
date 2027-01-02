package anchorstatus

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Queryer is the part of a database login the status read needs.
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGSource reads record_verification_result (migrations 0199, 0228 and 0239) through a login that holds SELECT on it: the verification login (every tenant) or a tenant's trust login (its own rows, bound by row
// security to the login's tenant, so another tenant's result is never returned, whatever the query says).
type PGSource struct{ DB Queryer }

// Latest returns the newest stored result of the tenant, by insertion order: a verifier whose clock jumped back still has its newest run last. ok is false when none is stored.
func (s PGSource) Latest(ctx context.Context, tenantID string) (Record, bool, error) {
	if s.DB == nil {
		return Record{}, false, errors.New("anchorstatus: the source has no database")
	}
	var r Record
	var voided int
	err := s.DB.QueryRow(ctx, `SELECT verified_at, chain_outcome, anchor_outcome, anchors_checked, anchor_findings, anchor_malformed, anchor_voided, newest_anchor_seq, newest_anchor_at
		FROM record_verification_result WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, tenantID).
		Scan(&r.VerifiedAt, &r.ChainOutcome, &r.AnchorOutcome, &r.Anchors, &r.Findings, &r.Malformed, &voided, &r.NewestSeq, &r.NewestAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("anchorstatus: read the newest result: %w", err)
	}
	r.Voided = &voided
	return r, true, nil
}
