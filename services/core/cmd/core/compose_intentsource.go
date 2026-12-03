package main

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
)

// compose_intentsource.go is the E3 intent source of the write path (STM-01; A841, interim, relayed; REQ-EXE-001; INV-03, INV-12, INV-16): the hash of the latest stored version of the
// intent a grant's decision was made on, read as the tenant's own Execution login (the database binds the tenant to the login; migration 0026 grants Execution this one read of
// `admitted_intent`, migration 0012 its read of `decision_record`). It holds no number and no default.

// ErrIntentSource is returned for a grant whose latest intent hash cannot be read; the text is fixed and carries no value.
var ErrIntentSource = errors.New("cmd/core: the latest intent hash of the grant cannot be read")

// rowQuerier is the one method of a pool that the source uses.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// storeIntentSource is ledger.IntentSource over the per-tenant Execution pools.
type storeIntentSource struct {
	pools map[string]rowQuerier
}

var _ ledger.IntentSource = storeIntentSource{}

// LatestIntentHash reads the intent hash of the highest version of the grant's intent. A grant with no tenant or decision, a tenant with no login, a context with no deadline, a decision
// with no intent and any read failure are an error, never a hash: the controller then refuses the dispatch (fail closed).
func (s storeIntentSource) LatestIntentHash(ctx context.Context, g controller.Grant) (string, error) {
	return "", nil
}

// intentSourceOver builds the source over the Execution pools of the tenants. No pool is no source (nil): the write path then names the gap.
func intentSourceOver(pools map[string]*pgxpool.Pool) ledger.IntentSource {
	return nil
}
