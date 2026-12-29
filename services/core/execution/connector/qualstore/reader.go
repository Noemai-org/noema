package qualstore

import (
	"context"
	"encoding/json"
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
	if r == nil || r.Pool == nil {
		return nil, errors.New("qualstore: the reader has no database or no verifier")
	}
	return r.read(ctx, r.Pool, tenantID, connectorRef, command)
}

// QualificationIn is Qualification read in the caller's transaction, by the same rules: the spend asks it in the transaction that spends the grant (REQ-EXE-010, INV-34).
func (r *Reader) QualificationIn(ctx context.Context, tx pgx.Tx, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	if r == nil || tx == nil {
		return nil, errors.New("qualstore: the reader has no transaction or no verifier")
	}
	return r.read(ctx, tx, tenantID, connectorRef, command)
}

func (r *Reader) read(ctx context.Context, db Queryer, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	if r.Verifier == nil {
		return nil, errors.New("qualstore: the reader has no database or no verifier")
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("qualstore: the read has no deadline")
	}
	if tenantID == "" || connectorRef == "" || command == "" {
		return nil, errors.New("qualstore: a tenant, a connector and a command are required")
	}
	var raw []byte
	err := db.QueryRow(ctx, latestSQL, tenantID, connectorRef, command).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("qualstore: read: %w", err)
	}
	q, err := connector.FromSigned(r.Verifier, tenantID, raw, connectorRef, command)
	if err != nil {
		return nil, nil // a newest record that does not verify is no qualification; the gate hands the command off (A953, A1024)
	}
	return q, nil
}

// InFlightHorizon returns absence_conditions.in_flight_horizon_seconds of the command's latest record, for the effect finding that reads a write's absence (A888). The record must verify exactly as in
// Qualification: no row, a row that does not verify and a read that cannot be made are all errors, and no number is ever defaulted. The context must carry a deadline.
func (r *Reader) InFlightHorizon(ctx context.Context, tenantID, connectorRef, command string) (int64, error) {
	if r == nil || r.Pool == nil || r.Verifier == nil {
		return 0, errors.New("qualstore: the reader has no database or no verifier")
	}
	if _, ok := ctx.Deadline(); !ok {
		return 0, errors.New("qualstore: the read has no deadline")
	}
	if tenantID == "" || connectorRef == "" || command == "" {
		return 0, errors.New("qualstore: a tenant, a connector and a command are required")
	}
	var raw []byte
	if err := r.Pool.QueryRow(ctx, latestSQL, tenantID, connectorRef, command).Scan(&raw); err != nil {
		return 0, fmt.Errorf("qualstore: read: %w", err)
	}
	if _, err := connector.FromSigned(r.Verifier, tenantID, raw, connectorRef, command); err != nil {
		return 0, errors.New("qualstore: the newest record does not verify")
	}
	var rec struct {
		Absence struct {
			Horizon int64 `json:"in_flight_horizon_seconds"`
		} `json:"absence_conditions"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil || rec.Absence.Horizon <= 0 {
		return 0, errors.New("qualstore: the record gives no in-flight horizon")
	}
	return rec.Absence.Horizon, nil
}
