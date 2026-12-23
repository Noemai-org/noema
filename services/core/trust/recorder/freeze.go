package recorder

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// RES-02, RES-04 (REQ-RES-002, INV-20; PERD 32.4, EC-E16; A793, A794): the freeze row of a contradiction or a confirmed compensation is appended in the transaction of the decision that found it,
// after STATE_RECONCILED and before DECISION_MADE and any grant. The two commit together or not at all.

// ErrFreezeNotWired is returned for a decision that freezes its target when the Writer has no freeze rows: the decision is refused, never recorded without its freeze.
var ErrFreezeNotWired = errors.New(errPrefix + "the decision freezes its target and the writer has no freeze rows")

// FreezeRows answers, inside the decision's transaction, which event freezes the target. It holds the target for the transaction, so two decisions about one target cannot both find it free, and
// returns nil when a row of the same cause is already open. An error means the Record could not answer: the decision is then not recorded.
type FreezeRows interface {
	PendingFreeze(ctx context.Context, tx pgx.Tx, s reconcile.FreezeSet) (*chain.Event, error)
}
