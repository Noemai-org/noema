package investigations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// move appends INVESTIGATION_STATE_CHANGED as core-workflows and then moves the row, comparing and swapping on the version the caller read under the row's lock (the Record comes first, PERD 32.4,
// EC-E16). It is the one place that moves a row; the caller holds the transaction and ends it.
func (s *Store) move(ctx context.Context, tx pgx.Tx, tenantID, corr string, ch orchestrator.Change) error {
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: ch.ID,
		Payload: map[string]any{"investigation_id": ch.ID, "from": string(ch.From), "to": string(ch.To), "from_version": ch.FromVersion, "to_version": ch.ToVersion}}); err != nil {
		return fmt.Errorf("%sappend %s: %w", errPrefix, eventType, err)
	}
	if ch.Contradicted {
		// PERD 28.2, A1964: the operator is told in this transaction, by the alert the Record already names. The compare and swap below lets a move happen once, and the alert with it.
		if err := s.alert(ctx, tx, tenantID, corr, ch.ID, map[string]any{"reason": reasonContradicted}); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE investigation SET state = $1, state_version = $2, updated_at = now() WHERE tenant_id = $3 AND investigation_id = $4 AND state_version = $5`,
		string(ch.To), ch.ToVersion, tenantID, ch.ID, ch.FromVersion)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23000" {
		return fmt.Errorf("%w: the database refused the move: %s", orchestrator.ErrStaleVersion, pe.Message)
	}
	if err != nil {
		return fmt.Errorf("%smove: %w", errPrefix, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("%w: the row moved first", orchestrator.ErrStaleVersion)
	}
	if ch.WaitUntil.IsZero() {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO wait_time (tenant_id, investigation_id, state_version, reevaluate_at) VALUES ($1, $2, $3, $4)`, tenantID, ch.ID, ch.ToVersion, ch.WaitUntil); err != nil {
		return fmt.Errorf("%skeep the time of the wait: %w", errPrefix, err)
	}
	return nil
}

// alert appends the operator's alert about an investigation, in the transaction of the move it is about: a fixed reason and counts, never a value of the request (AGENT-13).
func (s *Store) alert(ctx context.Context, tx pgx.Tx, tenantID, corr, investigationID string, payload map[string]any) error {
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: eventOpsAlert, ObjectRef: investigationID, Payload: payload}); err != nil {
		return fmt.Errorf("%sappend %s: %w", errPrefix, eventOpsAlert, err)
	}
	return nil
}
