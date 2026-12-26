// Package agentnonce is the Postgres nonce memory of the agent door (ING-01 release 2; design v4.3 §5.3 "Replay"; A2068, A2248; REQ-SEC-004; INV-12, INV-30): it claims the
// (key, nonce) of each verified agent request signature once per tenant, through migration 0219's agent_request_nonce_claim_t on the tenant's own core-edge emitter login.
package agentnonce

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

// Memory is one tenant's nonce memory. Red stub: it claims nothing.
type Memory struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

var _ proposalsig.NonceMemory = (*Memory)(nil)

// Claim claims (keyID, nonce) until until.
func (m *Memory) Claim(context.Context, string, string, time.Time) error { return nil }
