// Package agentnonce is the Postgres nonce memory of the agent door (ING-01 release 2; design v4.3 §5.3 "Replay"; A2068, A2248; REQ-SEC-004; INV-12, INV-30): it claims the
// (key, nonce) of each verified agent request signature once per tenant, through migration 0240's agent_request_nonce_claim_t on the tenant's own core-edge emitter login.
package agentnonce

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

// ErrUnavailable is a memory that could not answer. The database's own error stays reachable with errors.As and is never part of the text.
var ErrUnavailable = errors.New("agentnonce: the nonce memory could not answer")

type unavailable struct{ cause error }

func (e *unavailable) Error() string   { return ErrUnavailable.Error() }
func (e *unavailable) Unwrap() []error { return []error{ErrUnavailable, e.cause} }

// Memory is one tenant's nonce memory: Pool is that tenant's core-edge emitter login (the tenant comes from the login, migration 0240), and every claim has Timeout. Both are
// required; neither has a default (A2101).
type Memory struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

var _ proposalsig.NonceMemory = (*Memory)(nil)

// Claim claims (keyID, nonce) and holds it at least until until. A pair already held is proposalsig.ErrNonceUsed; anything else that is not a first claim is ErrUnavailable,
// which the Verifier answers as its own ErrUnavailable, never an acceptance.
func (m *Memory) Claim(ctx context.Context, keyID, nonce string, until time.Time) error {
	if m == nil || m.Pool == nil || m.Timeout <= 0 {
		return &unavailable{cause: errors.New("the memory has no pool or no timeout")}
	}
	cctx, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()
	var first bool
	if err := m.Pool.QueryRow(cctx, `SELECT agent_request_nonce_claim_t($1, $2, $3)`, keyID, nonce, until.UTC()).Scan(&first); err != nil {
		return &unavailable{cause: err}
	}
	if !first {
		return proposalsig.ErrNonceUsed
	}
	return nil
}
