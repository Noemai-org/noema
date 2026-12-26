package investigations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// HandedOff is an investigation that is ESCALATING although its handoff was verified: it is due its move to ESCALATED.
type HandedOff struct{ InvestigationID, CorrelationID string }

// arrived holds for a row i of investigation when the correlation's latest handoff was verified by Outcome (migrations 0207 and 0208).
const arrived = `EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = i.tenant_id AND v.handoff_ref = public.correlation_handoff_t(i.correlation_id))`

// HandoffArrived says whether Outcome verified the handoff of an investigation of the tenant (EXE-18; REQ-TRU-010, REQ-SEC-004; INV-04, INV-12; A1869, A1879, A1891). It is a read of the
// orchestrator's own login: no Record event is read here and nothing is decided. No such investigation is false.
func (s *Store) HandoffArrived(ctx context.Context, tenantID, investigationID string) (ok bool, err error) {
	err = s.readOnly(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.investigation i WHERE i.tenant_id = $1 AND i.investigation_id = $2 AND `+arrived+`)`, tenantID, investigationID).Scan(&ok)
	})
	return ok, err
}

// ListHandedOff lists at most limit investigations of the tenant that are ESCALATING and whose handoff arrived, in the order of their ids. One whose handoff did not arrive is never listed, so it
// takes no place on a page.
func (s *Store) ListHandedOff(ctx context.Context, tenantID string, limit int) (out []HandedOff, err error) {
	if limit < 1 {
		return nil, fmt.Errorf("%w: a page needs a limit", ErrRequest)
	}
	err = s.readOnly(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.investigation_id, i.correlation_id FROM public.investigation i WHERE i.tenant_id = $1 AND i.state = 'ESCALATING' AND `+arrived+`
			ORDER BY i.investigation_id LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[HandedOff])
		return err
	})
	return out, err
}

// readOnly runs f in a read-only transaction of the tenant's own login, with the checks of every read of this store.
func (s *Store) readOnly(ctx context.Context, tenantID string, f func(pgx.Tx) error) error {
	if err := needDeadline(ctx); err != nil {
		return err
	}
	if s == nil || s.Pool == nil {
		return fmt.Errorf("%w: the store is not configured", ErrRequest)
	}
	if !tenantRe.MatchString(tenantID) {
		return fmt.Errorf("%w: a tenant is outside its pattern", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	if err := f(tx); err != nil {
		return fmt.Errorf("%sread: %w", errPrefix, err)
	}
	return nil
}
