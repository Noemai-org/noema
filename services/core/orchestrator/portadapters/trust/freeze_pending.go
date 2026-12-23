package trustport

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

var _ recorder.FreezeRows = (*FreezeRow)(nil)

// PendingFreeze returns the freeze event the target needs, or nil when none is.
func (f *FreezeRow) PendingFreeze(context.Context, pgx.Tx, reconcile.FreezeSet) (*chain.Event, error) {
	return nil, nil // stub: written by the next commit
}
