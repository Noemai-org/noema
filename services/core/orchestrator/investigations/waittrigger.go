package investigations

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// This file takes an investigation out of WAITING without a person (OUT-04; REQ-RES-005 "a watch and a deadline", REQ-API-008, REQ-STM-001; INV-30, EC-E16): the row moves to EVALUATING on the version that
// was read, with its Record event, and the trigger is kept beside it in the same transaction. The evaluation that follows is the runner's; one that a stopped process owes is found from the trigger.

// TriggerCause says why a wait ended.
type TriggerCause string

// The causes.
const (
	CauseNotice   TriggerCause = "NOTICE"
	CauseDeadline TriggerCause = "DEADLINE"
)

// Trigger moves the investigation to EVALUATING, once: of two triggers, or a trigger and a person's message, the one that commits first has it and the other gets orchestrator.ErrStaleVersion. inboundID is the
// notice of a CauseNotice and empty for a deadline. inv is the row as the caller read it.
func (s *Store) Trigger(ctx context.Context, tenantID string, m *orchestrator.Machine, inv orchestrator.Investigation, cause TriggerCause, inboundID string, at time.Time) (orchestrator.Investigation, error) {
	if err := needDeadline(ctx); err != nil {
		return inv, err
	}
	if err := s.readyToWrite(); err != nil {
		return inv, err
	}
	if m == nil || !tenantRe.MatchString(tenantID) || !investigationRe.MatchString(inv.ID) || at.IsZero() || (cause == CauseNotice) != inboundIDRe.MatchString(inboundID) || (cause != CauseNotice && cause != CauseDeadline) {
		return inv, fmt.Errorf("%w: a trigger names a tenant, an investigation, a cause and a time, and a notice its event", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return inv, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	row, err := lockRow(ctx, tx, tenantID, inv.ID)
	if err != nil {
		return inv, err
	}
	if row.inv.State != stateWaiting || row.inv.Version != inv.Version {
		return inv, fmt.Errorf("%w: the row is %s at version %d", orchestrator.ErrStaleVersion, row.inv.State, row.inv.Version)
	}
	next, ch, err := m.Apply(row.inv, orchestrator.Command{To: "EVALUATING", ExpectedVersion: row.inv.Version})
	if err != nil {
		return inv, err
	}
	if err := s.move(ctx, tx, tenantID, row.corr, ch); err != nil {
		return inv, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO wait_trigger (tenant_id, investigation_id, state_version, cause, inbound_event_id, triggered_at) VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)`,
		tenantID, inv.ID, next.Version, string(cause), inboundID, at); err != nil {
		return inv, fmt.Errorf("%skeep the trigger: %w", errPrefix, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inv, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return next, nil
}

// Owed lists the investigations a trigger moved to EVALUATING and that are still there at that version: the evaluation did not end. Nothing was dispatched since, because a write moves the row first.
func (s *Store) Owed(ctx context.Context, tenantID string) ([]About, error) {
	return s.listAbout(ctx, tenantID, `EXISTS (SELECT 1 FROM wait_trigger t WHERE t.tenant_id = i.tenant_id AND t.investigation_id = i.investigation_id AND t.state_version = i.state_version) AND i.state = $2`, "EVALUATING")
}

// WaitingForATime lists the investigations that are WAITING, whose timers a restart starts again.
func (s *Store) WaitingForATime(ctx context.Context, tenantID string) ([]About, error) {
	return s.listAbout(ctx, tenantID, `i.state = $2`, stateWaiting)
}

// HandingOff lists the investigations that are ESCALATING: a person is asked to take each, and none has it for certain (A2315: one of them may still owe the start of its handoff).
func (s *Store) HandingOff(ctx context.Context, tenantID string) ([]About, error) {
	return s.listAbout(ctx, tenantID, `i.state = $2`, "ESCALATING")
}

// AboutOf reads one investigation in the same form. None, or another tenant's, is ErrNoInvestigation.
func (s *Store) AboutOf(ctx context.Context, tenantID, investigationID string) (About, error) {
	found, err := s.listAbout(ctx, tenantID, `i.investigation_id = $2`, investigationID)
	if err != nil {
		return About{}, err
	}
	if len(found) != 1 {
		return About{}, ErrNoInvestigation
	}
	return found[0], nil
}

func (s *Store) listAbout(ctx context.Context, tenantID, where, arg string) ([]About, error) {
	if err := needDeadline(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.Pool == nil || !tenantRe.MatchString(tenantID) {
		return nil, fmt.Errorf("%w: the store is not configured, or the tenant is outside its pattern", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	rows, err := tx.Query(ctx, `SELECT i.investigation_id, i.state, i.state_version, i.correlation_id,
		COALESCE((SELECT a.intent_id || '@' || a.version FROM admitted_intent a WHERE a.tenant_id = i.tenant_id AND a.correlation_id = i.correlation_id ORDER BY a.version DESC LIMIT 1), ''),
		(SELECT w.reevaluate_at FROM wait_time w WHERE w.tenant_id = i.tenant_id AND w.investigation_id = i.investigation_id AND w.state_version = i.state_version),
		(SELECT t.triggered_at FROM wait_trigger t WHERE t.tenant_id = i.tenant_id AND t.investigation_id = i.investigation_id AND t.state_version = i.state_version),
		COALESCE((SELECT a.intent_node FROM admitted_intent a WHERE a.tenant_id = i.tenant_id AND a.correlation_id = i.correlation_id ORDER BY a.version DESC LIMIT 1), '')
		FROM investigation i WHERE i.tenant_id = $1 AND `+where+` ORDER BY i.investigation_id`, tenantID, arg)
	if err != nil {
		return nil, fmt.Errorf("%slist the investigations: %w", errPrefix, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (About, error) {
		var a About
		var state string
		var until, triggered *time.Time
		err := r.Scan(&a.Investigation.ID, &state, &a.Investigation.Version, &a.CorrelationID, &a.IntentRef, &until, &triggered, &a.IntentNode)
		if until != nil {
			a.WaitUntil = until.UTC()
		}
		if triggered != nil {
			a.Triggered = triggered.UTC()
		}
		a.Investigation.State = orchestrator.State(state)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("%slist the investigations: %w", errPrefix, err)
	}
	return out, nil
}

// readyToWrite is ready without the input confirmation, which only a Start needs.
func (s *Store) readyToWrite() error {
	if s == nil || s.Pool == nil || s.Appender == nil {
		return errors.New(errPrefix + "the store is not configured")
	}
	return nil
}
