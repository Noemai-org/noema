// Package pgread reads, from Postgres, what the clarification timer needs: the facts of one investigation for lapse.Config, and the investigations that are waiting, for the
// reconciliation after a restart (AMB-05, REQ-AMB-006; INV-30). Red stub: not built.
package pgread

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// Pool starts the read transactions of the orchestrator's login (row-level security binds the tenant).
type Pool interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Reader reads the facts. Record gives the tenant's Record read login (record_read) or nil.
type Reader struct {
	Investigations Pool
	Record         func(tenantID string) chain.Queryer
	Config         lapse.Config
}

var errNotBuilt = errors.New("pgread: not built")

// Facts is the investigation as lapse.Config judges it.
func (r Reader) Facts(ctx context.Context, tenantID, investigationID string) (lapse.Investigation, error) {
	return lapse.Investigation{}, errNotBuilt
}

// NextLapse is workflows.LapseReader over Facts and lapse.Config.NextDue.
func (r Reader) NextLapse(ctx context.Context, tenantID, investigationID string) (workflows.LapseDue, error) {
	return workflows.LapseDue{}, errNotBuilt
}

// Waiting lists the investigations of the tenant that are AWAITING_CLARIFICATION or DORMANT, in id order.
func (r Reader) Waiting(ctx context.Context, tenantID string) ([]string, error) {
	return nil, errNotBuilt
}
