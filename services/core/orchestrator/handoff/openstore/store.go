// Package openstore writes the one opening of a handoff: the HANDOFF_OPENED Record event and its handoff_opened row, in the caller's transaction (EXE-18; REQ-TRU-010, REQ-AUD-001; INV-12; A1879, A1891).
// The control plane calls Open from its open route, after it has verified the operator's token and spent it in the same transaction. Nothing else calls it: loading, listing or prefetching a handoff has no path
// to this package. The package decides nothing about delivery; Outcome reads the event back and issues the verdict.
package openstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

var (
	// ErrConfig is a store with no appender.
	ErrConfig = errors.New("openstore: the store needs an appender")
	// ErrInvalid is a reference or an operator that is not of the contract's shape.
	ErrInvalid = errors.New("openstore: the handoff reference or the operator is not valid")
	// ErrNotFound is a reference that names no handoff of the login's tenant. Another tenant's handoff answers the same, so the caller learns nothing of it (REQ-SEC-004).
	ErrNotFound = errors.New("openstore: the tenant has no such handoff")
	// ErrShadow is a handoff whose decision was made in SHADOW: it was never handed off, so nobody opens it (A1891).
	ErrShadow = errors.New("openstore: a handoff made in SHADOW cannot be opened")
)

// Opening is the first and only opening of a handoff.
type Opening struct {
	HandoffRef string
	OpenedBy   string // operator:<sub>
	OpenedAt   time.Time
	EventID    string
}

// Store writes openings.
type Store struct {
	Appender *chain.Appender
}

// Open records that the operator opened the handoff, in tx, which is a transaction on the tenant's admin emitter login. The first call appends HANDOFF_OPENED and stores the row, and first is true. A later call
// writes nothing and returns the first opening unchanged, with first false, whoever makes it. An error writes nothing the caller may keep: the caller rolls tx back.
//
// tenantID and operator come from the verified operator token (INV-12). A tenant that is not the login's is refused as ErrNotFound.
func (s *Store) Open(ctx context.Context, tx pgx.Tx, tenantID, operator, handoffRef string) (o Opening, first bool, err error) {
	return Opening{}, false, errors.New("openstore: not built")
}
