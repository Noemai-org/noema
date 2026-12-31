package read

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-004, REQ-AUD-001, REQ-TRU-017; INV-04, INV-12, AGENT-13, AGENT-21; A1901 items 4 and 6, A1903, A2028): the approvals and the actions of the console's own tenant, as facts.
// The two functions are migration 0234's; the tenant is the login's and never an argument. Every read is one read-only transaction. This file decides nothing about a state or a word: console/derive does.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/console/derive"
)

// Cursor is where the next page starts: the time and the identifier of the last row of this one. It is the database's, never the page's.
type Cursor struct {
	At time.Time
	ID string
}

// ApprovalPage is one page of approvals and the database's time of the read.
type ApprovalPage struct {
	Rows []derive.ApprovalFacts
	Now  time.Time
	Next *Cursor
}

// ActionPage is one page of actions and the database's time of the read.
type ActionPage struct {
	Rows []derive.ActionFacts
	Now  time.Time
	Next *Cursor
}

const approvalColumns = `o_now, o_request_id, o_correlation_id, o_capability, o_requested_at, o_expires_at, o_packet_hash, o_packet_json, o_response, o_answered_at, o_expired,
	o_investigation_id, o_investigation_state, o_verdict, o_dispatched, o_slot_unknown, o_binding_hash`

func scanApproval(rows pgx.Rows) (derive.ApprovalFacts, time.Time, error) {
	var (
		now                                      time.Time
		f                                        derive.ApprovalFacts
		hash, js, resp, invID, invState, verdict *string
		answered                                 *time.Time
	)
	if err := rows.Scan(&now, &f.RequestID, &f.CorrelationID, &f.Capability, &f.RequestedAt, &f.ExpiresAt, &hash, &js, &resp, &answered, &f.Expired, &invID, &invState, &verdict, &f.Dispatched, &f.SlotUnknown, &f.BindingHash); err != nil {
		return f, now, err
	}
	f.AnsweredAt = answered
	for dst, src := range map[*string]*string{&f.PacketHash: hash, &f.PacketJSON: js, &f.Response: resp, &f.InvestigationID: invID, &f.InvestigationState: invState, &f.Verdict: verdict} {
		if src != nil {
			*dst = *src
		}
	}
	return f, now, nil
}

// Approvals reads a page of the login's own tenant's approvals: WAITING (soonest expiry first) or ALL (newest first). A request a newer one replaced is left out.
func (d *DB) Approvals(ctx context.Context, filter string, after *Cursor, size int) (ApprovalPage, error) {
	if (filter != "WAITING" && filter != "ALL") || size < 1 {
		return ApprovalPage{}, ErrBadPage
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return ApprovalPage{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var at *time.Time
	var id *string
	if after != nil {
		at, id = &after.At, &after.ID
	}
	rows, err := tx.Query(ctx, `SELECT `+approvalColumns+` FROM console_approvals_t($1, NULL, $2, $3, $4)`, filter, at, id, size+1)
	if err != nil {
		return ApprovalPage{}, ErrUnavailable
	}
	defer rows.Close()
	var pg ApprovalPage
	for rows.Next() {
		f, now, err := scanApproval(rows)
		if err != nil {
			return ApprovalPage{}, ErrUnavailable
		}
		pg.Rows, pg.Now = append(pg.Rows, f), now
	}
	if rows.Err() != nil {
		return ApprovalPage{}, ErrUnavailable
	}
	if len(pg.Rows) > size {
		pg.Rows = pg.Rows[:size]
		last := pg.Rows[size-1]
		c := Cursor{At: last.RequestedAt, ID: last.RequestID}
		if filter == "WAITING" {
			c.At = last.ExpiresAt
		}
		pg.Next = &c
	}
	if pg.Now.IsZero() {
		pg.Now = d.dbNow(ctx, tx)
	}
	return pg, nil
}

// dbNow is the database's time, for an empty page.
func (d *DB) dbNow(ctx context.Context, tx pgx.Tx) time.Time {
	var n time.Time
	if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&n); err != nil {
		return time.Time{}
	}
	return n
}

// Approval reads one request of the login's own tenant by its ID. A request that is not the tenant's is not found, the same as one that does not exist.
func (d *DB) Approval(ctx context.Context, id string) (derive.ApprovalFacts, time.Time, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return derive.ApprovalFacts{}, time.Time{}, false, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := tx.Query(ctx, `SELECT `+approvalColumns+` FROM console_approvals_t('ONE', $1, NULL, NULL, 1)`, id)
	if err != nil {
		return derive.ApprovalFacts{}, time.Time{}, false, ErrUnavailable
	}
	defer rows.Close()
	if !rows.Next() {
		if rows.Err() != nil {
			return derive.ApprovalFacts{}, time.Time{}, false, ErrUnavailable
		}
		return derive.ApprovalFacts{}, time.Time{}, false, nil
	}
	f, now, err := scanApproval(rows)
	if err != nil {
		return derive.ApprovalFacts{}, time.Time{}, false, ErrUnavailable
	}
	return f, now, true, nil
}

const actionColumns = `o_now, o_action_ref, o_state, o_updated_at, o_started_at, o_capability, o_target_masked, o_understood_at, o_gate_refused_at, o_evidence_at, o_decision_at, o_decision_outcome,
	o_decision_mode, o_decision_reason, o_approval_requested_at, o_approval_response, o_approval_answered_at, o_approval_expired, o_grant_at, o_grant_void_at, o_dispatch_at, o_slot_unknown_at,
	o_verdict_at, o_verdict`

func scanAction(rows pgx.Rows) (derive.ActionFacts, time.Time, error) {
	var (
		now                                               time.Time
		f                                                 derive.ActionFacts
		cap, target, outcome, mode, reason, resp, verdict *string
		expired                                           *bool
	)
	if err := rows.Scan(&now, &f.Ref, &f.State, &f.UpdatedAt, &f.StartedAt, &cap, &target, &f.UnderstoodAt, &f.GateRefusedAt, &f.EvidenceAt, &f.DecisionAt, &outcome, &mode, &reason,
		&f.ApprovalRequestedAt, &resp, &f.ApprovalAnsweredAt, &expired, &f.GrantAt, &f.GrantVoidAt, &f.DispatchAt, &f.SlotUnknownAt, &f.VerdictAt, &verdict); err != nil {
		return f, now, err
	}
	for dst, src := range map[*string]*string{&f.Capability: cap, &f.TargetMasked: target, &f.DecisionOutcome: outcome, &f.DecisionMode: mode, &f.DecisionReason: reason, &f.ApprovalResponse: resp, &f.Verdict: verdict} {
		if src != nil {
			*dst = *src
		}
	}
	f.ApprovalExpired = expired != nil && *expired
	return f, now, nil
}

// Actions reads a page of the login's own tenant's actions, newest change first.
func (d *DB) Actions(ctx context.Context, after *Cursor, size int) (ActionPage, error) {
	if size < 1 {
		return ActionPage{}, ErrBadPage
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return ActionPage{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var at *time.Time
	var id *string
	if after != nil {
		at, id = &after.At, &after.ID
	}
	rows, err := tx.Query(ctx, `SELECT `+actionColumns+` FROM console_actions_t(NULL, $1, $2, $3)`, at, id, size+1)
	if err != nil {
		return ActionPage{}, ErrUnavailable
	}
	defer rows.Close()
	var pg ActionPage
	for rows.Next() {
		f, now, err := scanAction(rows)
		if err != nil {
			return ActionPage{}, ErrUnavailable
		}
		pg.Rows, pg.Now = append(pg.Rows, f), now
	}
	if rows.Err() != nil {
		return ActionPage{}, ErrUnavailable
	}
	if len(pg.Rows) > size {
		pg.Rows = pg.Rows[:size]
		last := pg.Rows[size-1]
		pg.Next = &Cursor{At: last.UpdatedAt, ID: last.Ref}
	}
	if pg.Now.IsZero() {
		pg.Now = d.dbNow(ctx, tx)
	}
	return pg, nil
}

// Action reads one action of the login's own tenant. An action that is not the tenant's is not found, the same as one that does not exist.
func (d *DB) Action(ctx context.Context, ref string) (derive.ActionFacts, time.Time, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return derive.ActionFacts{}, time.Time{}, false, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := tx.Query(ctx, `SELECT `+actionColumns+` FROM console_actions_t($1, NULL, NULL, 1)`, ref)
	if err != nil {
		return derive.ActionFacts{}, time.Time{}, false, ErrUnavailable
	}
	defer rows.Close()
	if !rows.Next() {
		if rows.Err() != nil {
			return derive.ActionFacts{}, time.Time{}, false, ErrUnavailable
		}
		return derive.ActionFacts{}, time.Time{}, false, nil
	}
	f, now, err := scanAction(rows)
	if err != nil {
		return derive.ActionFacts{}, time.Time{}, false, ErrUnavailable
	}
	return f, now, true, nil
}
