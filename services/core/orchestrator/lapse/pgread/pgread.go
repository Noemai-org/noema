// Package pgread reads, from Postgres, what the clarification timer needs: the facts of one investigation for lapse.Config, the next lapse that follows from them, and the
// investigations that are waiting, for the reconciliation after a restart (AMB-05, REQ-AMB-006; INV-12, INV-30). Postgres is the authority: after a restart the timers are re-armed
// from these reads, never from Temporal's history.
//
// The state of an investigation comes from its row, read as the tenant's orchestrator login (row-level security binds the tenant). Its times come from the Record, read as the tenant's
// record_read login: the last activity is the latest INPUT_RECEIVED, CLARIFICATION_ANSWERED or INVESTIGATION_RESUMED of its correlation, or the move an answer made, the options were issued at the latest
// CLARIFICATION_REQUESTED that offered any (a SLOT question offers none, A814), an answer closes them, and they are expired when a CLARIFICATION_EXPIRED follows it. A fact the Record does not
// hold is an error, never a guess (INV-16).
//
// May import: the standard library, pgx, internal/contracts, orchestrator, orchestrator/lapse, record/chain and workflows (for the port's types). Must never: write, read a clock, or hold a duration (they are lapse.Rules').
package pgread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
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
	Rules          lapse.Rules
}

func (r Reader) ready(ctx context.Context) error {
	if r.Investigations == nil || r.Record == nil || r.Rules == nil {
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
	in, _, err := r.FactsAt(ctx, tenantID, orchestrator.State(state), corr)
	return in, err
}

// FactsAt is Facts for a caller that read the row itself, as the writer that holds the row's lock does. question is the id of the latest question, which CLARIFICATION_EXPIRED names; it is
// empty when there is none.
func (r Reader) FactsAt(ctx context.Context, tenantID string, state orchestrator.State, correlationID string) (in lapse.Investigation, question string, err error) {
	if err := r.ready(ctx); err != nil {
		return lapse.Investigation{}, "", err
	}
	in.State = state
	if state != stateAwaiting && state != stateDormant {
		return in, "", nil
	}
	q := r.Record(tenantID)
	if q == nil {
		return lapse.Investigation{}, "", ErrNoRecord
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return lapse.Investigation{}, "", fmt.Errorf("%sread the Record: %w", errPrefix, err)
	}
	waited := false // the investigation waited for a time or a notice since the person last wrote
	for _, row := range rows {
		if row.CorrelationID != correlationID {
			continue
		}
		at, err := atOf(row)
		if err != nil {
			return lapse.Investigation{}, "", err
		}
		switch row.EventType {
		case "INTENT_ADMITTED":
			if in.IntentNode, err = nodeOf(row); err != nil {
				return lapse.Investigation{}, "", err
			}
		case "INPUT_RECEIVED", "INVESTIGATION_RESUMED", "CLARIFICATION_ANSWERED":
			if strings.HasPrefix(row.ObjectRef, "inv_") {
				continue // the core's own repeat of an evaluation names the investigation (A2160); a person's resume names the intent
			}
			if at.After(in.LastActivity) {
				in.LastActivity = at
			}
			waited = false
			if row.EventType == "CLARIFICATION_ANSWERED" {
				in.OptionsIssued, in.OptionsExpired = time.Time{}, false // the answer used the question up: no options are open
			}
		case "INVESTIGATION_STATE_CHANGED":
			from, to, err := moveOf(row)
			if err != nil {
				return lapse.Investigation{}, "", err
			}
			// Only the person's answer makes this move: one that came too late for its options saves nothing, and the move is all the Record holds of it.
			answered := from == stateAwaiting && to == "INTERPRETING"
			waited = waited || from == "WAITING"
			if answered && at.After(in.LastActivity) {
				in.LastActivity = at
			}
		case "CLARIFICATION_REQUESTED":
			offers, err := offersOptions(row)
			if err != nil {
				return lapse.Investigation{}, "", err
			}
			question, in.OptionsIssued, in.OptionsExpired = row.ObjectRef, time.Time{}, false // a new request replaces the one before: an earlier expiry is not its own
			if offers {
				in.OptionsIssued = at
			}
			if waited && at.After(in.LastActivity) {
				in.LastActivity = at // the wait before it was the core's and not the person's silence, which starts at the question nobody could answer before (OUT-04)
			}
			waited = false
		case "CLARIFICATION_EXPIRED":
			in.OptionsExpired = true // the chain is in order, so this follows the latest request read so far
		}
	}
	return in, question, nil
}

// nodeOf is the intent node a recorded admission names. An admission that names none is an error: whose times apply would be a guess (A1972, INV-16).
func nodeOf(row chain.Row) (string, error) {
	var p struct {
		Node string `json:"intent_node"`
	}
	if row.Payload == nil || json.Unmarshal([]byte(*row.Payload), &p) != nil || p.Node == "" {
		return "", fmt.Errorf("%sa recorded admission names no intent node", errPrefix)
	}
	return p.Node, nil
}

// moveOf is the two states of a recorded move; a row without a payload names none.
func moveOf(row chain.Row) (from, to string, err error) {
	if row.Payload == nil {
		return "", "", nil
	}
	var p struct{ From, To string }
	if err := json.Unmarshal([]byte(*row.Payload), &p); err != nil {
		return "", "", fmt.Errorf("%sa recorded move cannot be read", errPrefix)
	}
	return p.From, p.To, nil
}

// offersOptions says whether a recorded question offered options. A SLOT question asks for a value and offers none, so the options' life is not its own (A814).
func offersOptions(row chain.Row) (bool, error) {
	if row.Payload == nil {
		return true, nil
	}
	var p struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal([]byte(*row.Payload), &p); err != nil {
		return false, fmt.Errorf("%sa recorded question cannot be read", errPrefix)
	}
	return p.Mode != string(contracts.ClarificationV1ModeSLOT), nil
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
	rule, err := r.Rules(ctx, tenantID, in.IntentNode)
	if err != nil {
		return workflows.LapseDue{}, fmt.Errorf("%sthe times of the investigation: %w", errPrefix, err)
	}
	at, action, err := rule.NextDue(in)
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
	rows, err := r.WaitingAt(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, w := range rows {
		out = append(out, w.InvestigationID)
	}
	return out, nil
}

// WaitingRow is one waiting investigation and the version its row has: the timer of a wait is named by both.
type WaitingRow struct {
	InvestigationID string
	Version         int64
}

// WaitingAt is Waiting with the version of each row.
func (r Reader) WaitingAt(ctx context.Context, tenantID string) ([]WaitingRow, error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	tx, err := r.Investigations.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT investigation_id, state_version FROM investigation WHERE tenant_id = $1 AND state IN ($2, $3) ORDER BY investigation_id`, tenantID, stateAwaiting, stateDormant)
	if err != nil {
		return nil, fmt.Errorf("%slist the waiting investigations: %w", errPrefix, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[WaitingRow])
	if err != nil {
		return nil, fmt.Errorf("%slist the waiting investigations: %w", errPrefix, err)
	}
	return out, nil
}
