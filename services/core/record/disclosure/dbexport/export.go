// Package dbexport produces the incident disclosure bundle of REC-15 from the Record in the database (REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13; rulings A20, A1025).
//
// It reads one tenant's chain through the tenant-bound Record read function, verifies the whole chain, then selects the exact range and cuts it down by the allowlist of record/disclosure.
//
// May import: record/chain, record/bundle, record/disclosure, pgx (the transaction type).
//
// Must never: be an HTTP route; read the Record except through record_read_chain_t; take the tenant from an argument other than the session; write anything.
//
// This file is a stub: the failing tests come first (AGENT-11) and the implementation follows.
package dbexport

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/disclosure"
)

// Errors the export returns. Each is a refusal: no document leaves with it.
var (
	ErrNoSession      = errors.New("dbexport: no session tenant")
	ErrNoConnection   = errors.New("dbexport: no connection to the Record")
	ErrIntegrity      = errors.New("dbexport: the Record chain did not verify")
	ErrTenantMismatch = errors.New("dbexport: the Record handle belongs to another tenant than the session")
	errNotBuilt       = errors.New("dbexport: not built")
)

// TxBeginner is what the export needs: a pool whose connections run as the session tenant's record_read login.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Session is what the edge's session check established (EDG-01). The tenant is never an argument of its own (INV-12).
type Session struct{ TenantID string }

// Range exports events from to to of the session tenant's Record as a disclosure document and its JSON.
func Range(ctx context.Context, db TxBeginner, s Session, from, to int64) (disclosure.Document, []byte, error) {
	return disclosure.Document{}, nil, errNotBuilt
}
