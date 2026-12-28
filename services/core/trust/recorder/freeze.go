package recorder

import (
	"context"
	"errors"
	"fmt"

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

// causeOf is the cause each freezing classification gives (A794).
var causeOf = map[reconcile.Classification]reconcile.FreezeCause{
	reconcile.ContradictoryState: reconcile.CauseContradiction, reconcile.CompensationConfirmed: reconcile.CauseCompensation}

// checkFreeze refuses a freeze that is not of this decision's tenant and correlation, names no target or rule set, or does not follow from the reconciliation the same request records.
func (w *Writer) checkFreeze(r Request) error {
	f := r.Freeze
	if f == nil {
		return nil
	}
	if f.TenantID != r.TenantID || f.CorrelationID != r.CorrelationID || f.Target == "" || f.RulesetID == "" {
		return fmt.Errorf("%w: the freeze is not of this decision's tenant and correlation, or names no target or rule set", ErrRequest)
	}
	if r.Reconciliation == nil {
		return fmt.Errorf("%w: a freeze follows from a reconciliation, and the request has none", ErrRequest)
	}
	c, _ := reconcile.ParseClassification(r.Reconciliation.Classification)
	if cause, freezes := causeOf[c]; !freezes || f.Cause != cause {
		return fmt.Errorf("%w: the freeze does not follow from the reconciliation of the request", ErrRequest)
	}
	if w.Freezes == nil {
		return ErrFreezeNotWired
	}
	return nil
}

// pendingFreeze asks for the freeze event of the request, before anything is appended: the target is held first and the chain after it, the order a clearing takes them in too.
func (w *Writer) pendingFreeze(ctx context.Context, tx pgx.Tx, r Request) (*chain.Event, error) {
	if r.Freeze == nil {
		return nil, nil
	}
	ev, err := w.Freezes.PendingFreeze(ctx, tx, *r.Freeze)
	if err != nil {
		return nil, fmt.Errorf("%sread the freeze of the target: %w", errPrefix, err)
	}
	return ev, nil
}
