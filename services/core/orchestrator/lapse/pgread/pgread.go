// Package pgread reads, from Postgres, what the clarification timer needs: the facts of one investigation for lapse.Config, the next lapse that follows from them, and the
// investigations that are waiting, for the reconciliation after a restart (AMB-05, REQ-AMB-006; INV-12, INV-30). Postgres is the authority: after a restart the timers are re-armed
// from these reads, never from Temporal's history.
//
// The state of an investigation comes from its row, read as the tenant's orchestrator login (row-level security binds the tenant). Its times come from the Record, read as the tenant's
// record_read login: the last activity is the latest INPUT_RECEIVED or CLARIFICATION_ANSWERED of its correlation, the options were issued at the latest CLARIFICATION_REQUESTED, and they
// are expired when a CLARIFICATION_EXPIRED follows it. A fact the Record does not hold is an error, never a guess (INV-16).
//
// May import: the standard library, pgx, orchestrator/lapse, record/chain and workflows (for the port's types). Must never: write, read a clock, or hold a duration (they are lapse.Config's).
package pgread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const errPrefix = "pgread: "

var (
	// ErrNotConfigured is returned by a Reader with no pool or no Record reader.
	ErrNotConfigured = errors.New(errPrefix + "the reader is not configured")
	// ErrNoInvestigation: there is no such investigation for this tenant; another tenant's is not told apart from none.
	ErrNoInvestigation = errors.New(errPrefix + "no such investigation")
	// ErrNoRecord is returned when the tenant has no Record reader: the times cannot be read, and none is guessed.
	ErrNoRecord = errors.New(errPrefix + "the tenant's Record cannot be read")
	// ErrDeadline is returned for a context with no deadline.
	ErrDeadline = errors.New(errPrefix + "the context needs a deadline")
)

// Pool starts the read transactions of the orchestrator's login (row-level security binds the tenant).
type Pool interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Reader reads the facts. Record gives the tenant's Record read login (record_read), or nil when there is none.
type Reader struct {
	Investigations Pool
	Record         func(tenantID string) chain.Queryer
	Config         lapse.Config
}

func (r Reader) ready(ctx context.Context) error {
	if r.Investigations == nil || r.Record == nil {
		return ErrNotConfigured
	}
	if _, ok := ctx.Deadline(); !ok {
		return ErrDeadline
	}
	return nil
}

const (
	stateAwaiting = "AWAITING_CLARIFICATION"
	stateDormant  = "DORMANT"
)

// Facts is the investigation as lapse.Config judges it. An investigation that is not waiting is returned with its state alone: nothing is read from the Record for it.
func (r Reader) Facts(ctx context.Context, tenantID, investigationID string) (lapse.Investigation, error) {
	if err := r.ready(ctx); err != nil {
		return lapse.Investigation{}, err
	}
	state, corr, err := r.row(ctx, tenantID, investigationID)
	if err != nil {
		return lapse.Investigation{}, err
	}
	in := lapse.Investigation{State: orchestrator.State(state)}
	if state != stateAwaiting && state != stateDormant {
		return in, nil
	}
	q := r.Record(tenantID)
	if q == nil {
		return lapse.Investigation{}, ErrNoRecord
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return lapse.Investigation{}, fmt.Errorf("%sread the Record: %w", errPrefix, err)
	}
	for _, row := range rows {
		if row.CorrelationID != corr {
			continue
		}
		at, err := atOf(row)
		if err != nil {
			return lapse.Investigation{}, err
		}
		switch row.EventType {
		case "INPUT_RECEIVED", "CLARIFICATION_ANSWERED":
			if at.After(in.LastActivity) {
				in.LastActivity = at
			}
		case "CLARIFICATION_REQUESTED":
			in.OptionsIssued, in.OptionsExpired = at, false // a new request is a new set of options: an earlier expiry is not theirs
		case "CLARIFICATION_EXPIRED":
			in.OptionsExpired = true // the chain is in order, so this follows the latest request read so far
		}
	}
	return in, nil
}

func (r Reader) row(ctx context.Context, tenantID, investigationID string) (state, corr string, err error) {
	tx, err := r.Investigations.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return "", "", fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = tx.QueryRow(ctx, `SELECT state, correlation_id FROM investigation WHERE tenant_id = $1 AND investigation_id = $2`, tenantID, investigationID).Scan(&state, &corr)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNoInvestigation
	}
	if err != nil {
		return "", "", fmt.Errorf("%sread the investigation: %w", errPrefix, err)
	}
	return state, corr, nil
}

// atOf is the time of a stored event: the `at` of its signed body.
func atOf(row chain.Row) (time.Time, error) {
	var b struct {
		At string `json:"at"`
	}
	if err := json.Unmarshal([]byte(row.Body), &b); err != nil || b.At == "" {
		return time.Time{}, fmt.Errorf("%sa Record event has no time", errPrefix)
	}
	at, err := time.Parse("2006-01-02T15:04:05.000Z", b.At)
	if err != nil {
		return time.Time{}, fmt.Errorf("%sa Record event has a time out of its form", errPrefix)
	}
	return at.UTC(), nil
}

// NextLapse is workflows.LapseReader over Facts and lapse.Config.NextDue. An investigation that is not waiting has nothing due (the zero LapseDue).
func (r Reader) NextLapse(ctx context.Context, tenantID, investigationID string) (workflows.LapseDue, error) {
	in, err := r.Facts(ctx, tenantID, investigationID)
	if err != nil {
		return workflows.LapseDue{}, err
	}
	at, action, err := r.Config.NextDue(in)
	if err != nil {
		return workflows.LapseDue{}, err
	}
	if action == lapse.None {
		return workflows.LapseDue{}, nil
	}
	return workflows.LapseDue{Action: string(action), DueAt: at}, nil
}

// Waiting lists the investigations of the tenant that are AWAITING_CLARIFICATION or DORMANT, in id order: the ones whose timers a restart re-arms.
func (r Reader) Waiting(ctx context.Context, tenantID string) ([]string, error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	tx, err := r.Investigations.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT investigation_id FROM investigation WHERE tenant_id = $1 AND state IN ($2, $3) ORDER BY investigation_id`, tenantID, stateAwaiting, stateDormant)
	if err != nil {
		return nil, fmt.Errorf("%slist the waiting investigations: %w", errPrefix, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("%sread an id: %w", errPrefix, err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%slist the waiting investigations: %w", errPrefix, err)
	}
	return out, nil
}
