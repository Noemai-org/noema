package trustport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// RefusalAdapter records a refusal at T1 that has no admitted intent (A2156, Interim; TRU-14; REQ-TRU-001, REQ-AUD-001; EC-E16) and closes the periods the refusals of a principal are counted in. The count, the
// refusal and the summary are one transaction. When the count cannot be kept the refusal is written on its own, so none is lost for the sake of a limit.
type RefusalAdapter struct {
	begin     TxBeginner
	writer    recorder.Refusals
	txTimeout time.Duration
	uncounted func(tenantID string, cause error)
}

var _ intake.Refusals = (*RefusalAdapter)(nil)

// RefusalConfig builds a RefusalAdapter. Everything is required and nothing has a default: TxTimeout bounds each transaction, as RecorderConfig.TxTimeout does, and Uncounted is told of a refusal that was written
// without being counted, with the error that stopped the count.
type RefusalConfig struct {
	Begin     TxBeginner
	Appender  *chain.Appender
	IDs       chain.IDSource
	TxTimeout time.Duration
	Uncounted func(tenantID string, cause error)
}

// NewRefusalAdapter builds the adapter; a missing part is ErrConfig.
func NewRefusalAdapter(c RefusalConfig) (*RefusalAdapter, error) {
	if c.Begin == nil || c.Appender == nil || c.IDs == nil || c.TxTimeout <= 0 || c.Uncounted == nil {
		return nil, ErrConfig
	}
	return &RefusalAdapter{begin: c.Begin, writer: recorder.Refusals{Appender: c.Appender, IDs: c.IDs}, txTimeout: c.TxTimeout, uncounted: c.Uncounted}, nil
}

// RecordRefusal implements intake.Refusals. A nil error means that the refusal has its event, or a place in the count its principal's summary will give, or that the Record already held it. After a commit whose answer
// was lost (ErrCommit) nothing more is written: the same request asked again finds its event.
func (a *RefusalAdapter) RecordRefusal(ctx context.Context, r intake.RefusalRequest) error {
	if _, ok := ctx.Deadline(); !ok {
		return ErrNoDeadline
	}
	ref := recorder.Refusal{TenantID: r.TenantID, PrincipalID: r.PrincipalID, CorrelationID: r.CorrelationID, ReasonCodes: r.ReasonCodes, ReferenceHash: r.ReferenceHash, Key: r.Key}
	id, err := a.writer.EventID(ref)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRecordRequest, err)
	}
	counted := a.inTx(ctx, r.TenantID, func(ctx context.Context, tx pgx.Tx) (bool, error) {
		known, write, ended, err := a.writer.Count(ctx, tx, ref, id)
		if err != nil || known {
			return false, err
		}
		if ended != nil {
			if err := a.writer.Summarise(ctx, tx, r.TenantID, r.PrincipalID, *ended); err != nil {
				return false, err
			}
		}
		if !write {
			return true, nil
		}
		return a.writer.Write(ctx, tx, ref, id)
	})
	if counted == nil || errors.Is(counted, ErrCommit) || ctx.Err() != nil {
		return counted
	}
	if err := a.inTx(ctx, r.TenantID, func(ctx context.Context, tx pgx.Tx) (bool, error) { return a.writer.Write(ctx, tx, ref, id) }); err != nil {
		return errors.Join(err, counted)
	}
	a.uncounted(r.TenantID, counted)
	return nil
}

// SweepDue closes at most limit ended periods of the tenant, each in its own transaction, and appends the summary of each that has one. It is what writes the summary of a principal that is never refused again.
func (a *RefusalAdapter) SweepDue(ctx context.Context, tenantID string, limit int) error {
	if _, ok := ctx.Deadline(); !ok {
		return ErrNoDeadline
	}
	for more, i := true, 0; more && i < limit; i++ {
		if err := a.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) (bool, error) {
			var err error
			more, err = a.writer.Close(ctx, tx, tenantID)
			return more, err
		}); err != nil {
			return err
		}
	}
	return nil
}

// inTx runs f in one transaction of the tenant's Trust login and commits it when f says so; it is rolled back otherwise, with f's error.
func (a *RefusalAdapter) inTx(ctx context.Context, tenantID string, f func(context.Context, pgx.Tx) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, a.txTimeout)
	defer cancel()
	tx, err := a.begin.Begin(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("trustport: begin: %w", err)
	}
	commit, err := f(ctx, tx)
	if err == nil {
		err = ctx.Err() // a request that ended while it ran is not committed
	}
	if err != nil || !commit {
		rollback(ctx, tx)
		return err
	}
	cc, ccancel := context.WithTimeout(context.WithoutCancel(ctx), commitBound)
	defer ccancel()
	if err := tx.Commit(cc); err != nil {
		rollback(ctx, tx)
		return fmt.Errorf("%w: %w", ErrCommit, err)
	}
	return nil
}
