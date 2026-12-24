package investigations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// This file applies a lapse of the clarification timer and records a resume (AMB-05; REQ-AMB-006, REQ-AUD-001; INV-12, INV-16, INV-30, EC-E16): each is one transaction with its Record event.

const (
	eventExpired = "CLARIFICATION_EXPIRED"
	eventResumed = "INVESTIGATION_RESUMED"
)

// LapseFacts reads what the Record holds of a waiting investigation (orchestrator/lapse/pgread.Reader).
type LapseFacts interface {
	FactsAt(ctx context.Context, tenantID string, state orchestrator.State, correlationID string) (in lapse.Investigation, question string, err error)
}

// Lapses applies the lapses of one tenant's investigations. Rules gives the times of the pack that declares the investigation's intent (A1972, AGENT-16).
type Lapses struct {
	Store   *Store
	Machine *orchestrator.Machine
	Facts   LapseFacts
	Rules   lapse.Rules
	Clock   clock.Clock
}

// Apply applies the action when it is the one due now, and says whether it did. It decides from Postgres and never from the caller's timer (INV-30): in one transaction it locks the row and then
// the tenant's Record, so no answer can be recorded between the read of the facts and the commit, judges the facts at its own clock, and appends the event before the row moves. An action
// that is no longer due, or was applied before, changes nothing. No session is needed: nobody asked for a lapse, and the row's tenant is the login's.
func (l Lapses) Apply(ctx context.Context, tenantID, investigationID string, action lapse.Action) (bool, error) {
	if err := needDeadline(ctx); err != nil {
		return false, err
	}
	if l.Store == nil || l.Store.Pool == nil || l.Store.Appender == nil || l.Machine == nil || l.Facts == nil || l.Clock == nil || l.Rules == nil {
		return false, fmt.Errorf("%w: the lapses are not configured", ErrRequest)
	}
	if !tenantRe.MatchString(tenantID) || !investigationRe.MatchString(investigationID) || action == lapse.None {
		return false, fmt.Errorf("%w: a lapse names a tenant, an investigation and an action", ErrRequest)
	}
	tx, err := l.Store.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	row, err := lockRow(ctx, tx, tenantID, investigationID)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM record_lock_head_t()`); err != nil {
		return false, fmt.Errorf("%slock the Record: %w", errPrefix, err)
	}
	in, question, err := l.Facts.FactsAt(ctx, tenantID, row.inv.State, row.corr)
	if err != nil {
		return false, fmt.Errorf("%sread the facts: %w", errPrefix, err)
	}
	rule, err := l.Rules(ctx, tenantID, in.IntentNode)
	if err != nil {
		return false, fmt.Errorf("%sread the times: %w", errPrefix, err)
	}
	due, err := rule.Next(in, l.Clock.Now())
	if err != nil {
		return false, fmt.Errorf("%sjudge the facts: %w", errPrefix, err)
	}
	if due != action {
		return false, nil
	}
	if err := l.write(ctx, tx, tenantID, row, action, question); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return true, nil
}

// write appends the one event of the lapse and moves the row when the lapse is a state change, by the transition table.
func (l Lapses) write(ctx context.Context, tx pgx.Tx, tenantID string, row lockedRow, action lapse.Action, question string) error {
	var to orchestrator.State
	switch action {
	case lapse.ExpireOptions:
		if question == "" {
			return errors.New(errPrefix + "the Record names no question whose options expired")
		}
		// The orchestrator records it: the timer is its own and Trust decided nothing here (the safer reading; the emitter is not ruled, status/AMB-05.md).
		if _, err := l.Store.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: row.corr, WrittenBy: emitter, Actor: emitter, EventType: eventExpired, ObjectRef: question,
			Payload: map[string]any{"clarification_id": question}}); err != nil {
			return fmt.Errorf("%sappend %s: %w", errPrefix, eventExpired, err)
		}
		return nil
	case lapse.GoDormant:
		to = "DORMANT"
	case lapse.ExpireDormant:
		to = "EXPIRED"
	default:
		return fmt.Errorf("%w: the action is not a lapse", ErrRequest)
	}
	_, ch, err := l.Machine.Apply(row.inv, orchestrator.Command{To: to, ExpectedVersion: row.inv.Version})
	if err != nil {
		return err
	}
	return l.Store.move(ctx, tx, tenantID, row.corr, ch)
}

// Resume takes a DORMANT investigation back to INTERPRETING for the person who came back, and appends INVESTIGATION_RESUMED before the move, in one transaction (REQ-AMB-006). actor is the
// returning session as the Record names a principal, and intentID and version name the last admitted version. A session of another principal is refused as "no such investigation" (INV-12), and
// a row that is not DORMANT at inv's version is ErrStaleVersion: a resume is made once.
func (s *Store) Resume(ctx context.Context, sess orchestrator.Session, m *orchestrator.Machine, inv orchestrator.Investigation, actor, intentID string, version int) (orchestrator.Investigation, error) {
	if err := needDeadline(ctx); err != nil {
		return inv, err
	}
	if err := checkSession(sess); err != nil {
		return inv, err
	}
	if s == nil || s.Pool == nil || s.Appender == nil || m == nil || !investigationRe.MatchString(inv.ID) || actor == "" || intentID == "" || version < 1 {
		return inv, fmt.Errorf("%w: a resume names an investigation, an actor and an admitted version", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return inv, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	row, err := lockRow(ctx, tx, sess.TenantID, inv.ID)
	if err != nil {
		return inv, err
	}
	if row.principal != sess.PrincipalID {
		return inv, ErrNoInvestigation
	}
	if row.inv.State != "DORMANT" || row.inv.Version != inv.Version {
		return inv, fmt.Errorf("%w: the row is %s at version %d", orchestrator.ErrStaleVersion, row.inv.State, row.inv.Version)
	}
	next, ch, err := m.Apply(row.inv, orchestrator.Command{To: "INTERPRETING", ExpectedVersion: row.inv.Version})
	if err != nil {
		return inv, err
	}
	if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: sess.TenantID, CorrelationID: row.corr, WrittenBy: emitter, Actor: actor, EventType: eventResumed, ObjectRef: intentID,
		Payload: map[string]any{"prior_intent_id": intentID, "prior_version": version}}); err != nil {
		return inv, fmt.Errorf("%sappend %s: %w", errPrefix, eventResumed, err)
	}
	if err := s.move(ctx, tx, sess.TenantID, row.corr, ch); err != nil {
		return inv, err
	}
	if err := tx.Commit(ctx); err != nil {
		return inv, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return next, nil
}

type lockedRow struct {
	inv             orchestrator.Investigation
	corr, principal string
}

// lockRow reads the row and holds it until the transaction ends. Another tenant's investigation, or none, is ErrNoInvestigation: the two are not told apart.
func lockRow(ctx context.Context, tx pgx.Tx, tenantID, investigationID string) (lockedRow, error) {
	r := lockedRow{inv: orchestrator.Investigation{ID: investigationID}}
	var state string
	err := tx.QueryRow(ctx, `SELECT state, state_version, correlation_id, principal_ref FROM investigation WHERE tenant_id = $1 AND investigation_id = $2 FOR UPDATE`, tenantID, investigationID).
		Scan(&state, &r.inv.Version, &r.corr, &r.principal)
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedRow{}, ErrNoInvestigation
	}
	if err != nil {
		return lockedRow{}, fmt.Errorf("%sread: %w", errPrefix, err)
	}
	r.inv.State = orchestrator.State(state)
	return r, nil
}
