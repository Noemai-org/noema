package exposure

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// RecordRows reads the verified rows of one tenant's chain: the tenant comes from the database login of the reader (chain.ReadChain, DEBT-04), and the rows have been verified from genesis. An
// implementation that cannot say so does not belong here. It is the one way Trust learns what Outcome did (A1113): the Record, never an Outcome table.
type RecordRows interface {
	Rows(ctx context.Context, tenantID string) ([]chain.Row, error)
}

// PoolRows reads the chain of the tenant the pool's login is, in one REPEATABLE READ read-only transaction, and verifies it from genesis for tenantID: a login of another tenant gives rows that do
// not verify as tenantID's, and the read is an error (INV-12).
type PoolRows struct{ Pool *pgxpool.Pool }

var _ RecordRows = PoolRows{}

// Rows implements RecordRows.
func (p PoolRows) Rows(ctx context.Context, tenantID string) ([]chain.Row, error) {
	if p.Pool == nil {
		return nil, ErrConfig
	}
	if !chain.ValidTenantID(tenantID) {
		return nil, ErrRequest
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, ErrConfig
	}
	tx, err := p.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("%w: begin", ErrUnreadableRecord)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := chain.ReadChain(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadableRecord, err)
	}
	if _, err := chain.VerifyRows(tenantID, rows); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadableRecord, err)
	}
	return rows, nil
}
