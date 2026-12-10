package qualstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
)

// Queryer is the one call the reader makes of the database: the Execution login's pool.
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// latestSQL asks for the one newest record of the tenant's own command. The tenant is also the login's by row security; naming it here is the second fence (REQ-SEC-004). Values are bound.
const latestSQL = `SELECT record FROM connector_qualification WHERE tenant_id = $1 AND connector_id = $2 AND command = $3 ORDER BY qualified_at DESC LIMIT 1`

// Reader is the controller's Qualifier over the qualification table. Both parts are required: with either missing, every read is an error.
type Reader struct {
	Pool     Queryer
	Verifier connector.SignatureVerifier
}

// Qualification returns the qualification of the command's latest record: nil with no error when there is no row or the newest row does not verify, an error when the read cannot be made.
// The context must carry a deadline (INV-03: a read the controller waits on is bounded).
func (r *Reader) Qualification(ctx context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	if r == nil || r.Pool == nil || r.Verifier == nil {
		return nil, errors.New("qualstore: the reader has no database or no verifier")
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("qualstore: the read has no deadline")
	}
	if tenantID == "" || connectorRef == "" || command == "" {
		return nil, errors.New("qualstore: a tenant, a connector and a command are required")
	}
	var raw []byte
	err := r.Pool.QueryRow(ctx, latestSQL, tenantID, connectorRef, command).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("qualstore: read: %w", err)
	}
	q, err := connector.FromSigned(r.Verifier, raw, connectorRef, command)
	if err != nil {
		return nil, nil // a newest record that does not verify is no qualification; the gate hands the command off (A953, A1024)
	}
	return q, nil
}
