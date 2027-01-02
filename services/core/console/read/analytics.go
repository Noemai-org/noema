package read

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-04, INV-12, INV-25, AGENT-21; A1901 items 1 and 2, A1903, A1904): the facts the dashboard and the analytics are counted from. Nine functions of
// the console's login (migration 0235) give a row for each action, decision, receipt, approval, handoff, exposure and version change of the login's own tenant, in a window; this file reads all nine (the ninth, console_action_requirements_t, is migration 0242) in ONE
// repeatable-read, read-only transaction, so every figure says one instant, and returns them as they are. Nothing here counts, words or judges: console/metrics does, from these rows, and a row holds no
// document and no person. The tenant is the login's, never an argument (INV-12), and no figure is ever read from a log (A1903).

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ActionFact is one action (an investigation) requested or ended in the window.
type ActionFact struct {
	ID                  string
	Correlation         string // links the action to its decisions; never leaves the backend
	State               string
	RequestedAt         *time.Time // the Record's INPUT_RECEIVED time; nil when the event is not found
	UpdatedAt           time.Time
	Channel             *string
	Capability          *string
	PackVersion         *string
	Mode                *string
	FirstDecisionAt     *time.Time
	AllowIssuedAt       *time.Time
	HasGrant            bool
	Receipts            int
	AllAchieved         *bool // nil when the action has no verdict
	LatestUnknown       *bool
	FirstAchievedAt     *time.Time
	Approval            string // NONE, WAITING, ACCEPT, DECLINE or EXPIRED
	ApprovalRequestedAt *time.Time
	ApprovalAnsweredAt  *time.Time
	// the three facts of migration 0242, from the newest DECISION_MADE that says (by sequence) and from the verdicts; the zero value is "the Record does not say"
	NeedsWrite     *bool   // whether the request needed a write; nil when no decision of the action says (unknown is never false)
	RecordedMode   *string // the mode that decision was made in; nil when none is recorded
	VerdictsDiffer bool    // the verdict newest by stamp and the one newest by id are not the same: the action is never counted as achieved
}

// DecisionFact is one decision recorded in the window.
type DecisionFact struct {
	ID          string
	Correlation string
	CreatedAt   time.Time
	Outcome     string
	Reasons     []string
	PackVersion *string
	Capability  *string
	Channel     *string
	Mode        *string
	SLAPhase    *string
}

// ReceiptFact is one receipt dispatched or verified in the window, or whose outcome is unknown now.
type ReceiptFact struct {
	ID               string
	State            string
	Action           string
	DispatchedAt     time.Time
	LatestVerdict    *string
	LatestVerifiedAt *time.Time
	UnknownAt        []time.Time
	Capability       *string
	Channel          *string
	PackVersion      *string
	Mode             *string
}

// ApprovalFact is one approval request made in the window or still waiting.
type ApprovalFact struct {
	ID          string
	RequestedAt time.Time
	ExpiresAt   time.Time
	State       string // WAITING, ACCEPT, DECLINE or EXPIRED
	AnsweredAt  *time.Time
	Capability  string
	Channel     *string
	PackVersion *string
	Mode        *string
}

// HandoffFact is one handoff made, or opened, in the window.
type HandoffFact struct {
	At          time.Time
	Mode        string
	OpenedAt    *time.Time
	Capability  *string
	Channel     *string
	PackVersion *string
}

// ExposureFact is one reservation of a currency unit made in the window, verified in it or still held.
type ExposureFact struct {
	Unit       string
	Magnitude  int64
	Released   bool
	AchievedAt *time.Time
	Capability *string
	Channel    *string
	Pack       *string
	Mode       *string
}

// LimitFact is the tenant's limit for one currency unit.
type LimitFact struct {
	Unit  string
	Limit int64
}

// VersionFact is one change of the policy, the pack or a mode in the window.
type VersionFact struct {
	At         time.Time
	Kind       string // POLICY, PACK or MODE
	Capability *string
	ModeWord   *string
}

// Facts is everything one read of the dashboard or the analytics counts, as of one instant.
type Facts struct {
	From, To   time.Time
	AsOf       time.Time
	Actions    []ActionFact
	Decisions  []DecisionFact
	Receipts   []ReceiptFact
	Approvals  []ApprovalFact
	Handoffs   []HandoffFact
	Exposure   []ExposureFact
	Limits     []LimitFact
	OtherUnits int64 // envelopes of a unit that is not a currency
	Versions   []VersionFact
}

// FactsSource is where the dashboard and the analytics read their facts. The database implements it; a test supplies another.
type FactsSource interface {
	Facts(ctx context.Context, from, to, asOf time.Time) (Facts, error)
}

var _ FactsSource = (*DB)(nil)

// maxFactRows bounds every list of facts: a window that holds more is refused whole, never cut (a cut would be a figure that is not the figure). The bound is the enterprise's page budget (A2028); the
// default of the reader is none, so a caller that has no bound passes zero and is refused.
var errTooMany = errors.New("read: the window holds more rows than the bound")

// ErrTooManyRows is returned when a window holds more rows of one kind than the bound the caller gave.
var ErrTooManyRows = errTooMany

// WithFactBound returns the reader with the most rows of one kind that a read of the facts may hold (the enterprise's setting, no default: AGENT-16). Without it Facts refuses every read.
func (d *DB) WithFactBound(n int) (*DB, error) {
	if n < 1 {
		return nil, errors.New("read: the bound of the facts is a positive number")
	}
	c := *d
	c.maxFacts = n
	return &c, nil
}

// Facts reads the nine functions for the window [from, to) at the instant asOf. The bound set by WithFactBound limits each list; a longer one is ErrTooManyRows and no figure is made of a part.
func (d *DB) Facts(ctx context.Context, from, to, asOf time.Time) (Facts, error) {
	return d.FactsBounded(ctx, from, to, asOf, d.maxFacts)
}

// FactsBounded is Facts with a bound on the rows of each list; zero is no read at all (a caller that has no bound is refused).
func (d *DB) FactsBounded(ctx context.Context, from, to, asOf time.Time, maxRows int) (Facts, error) {
	if maxRows < 1 || !from.Before(to) || asOf.IsZero() {
		return Facts{}, ErrBadPage
	}
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return Facts{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	f := Facts{From: from, To: to, AsOf: asOf}
	if f.Actions, err = readActions(ctx, tx, from, to, asOf, maxRows); err != nil {
		return Facts{}, err
	}
	if err = readRequirements(ctx, tx, from, to, maxRows, f.Actions); err != nil {
		return Facts{}, err
	}
	if f.Decisions, err = readDecisions(ctx, tx, from, to, maxRows); err != nil {
		return Facts{}, err
	}
	if f.Receipts, err = readReceipts(ctx, tx, from, to, maxRows); err != nil {
		return Facts{}, err
	}
	if f.Approvals, err = readApprovals(ctx, tx, from, to, asOf, maxRows); err != nil {
		return Facts{}, err
	}
	if f.Handoffs, err = readHandoffs(ctx, tx, from, to, maxRows); err != nil {
		return Facts{}, err
	}
	if f.Exposure, err = readExposure(ctx, tx, from, to, maxRows); err != nil {
		return Facts{}, err
	}
	if f.Limits, f.OtherUnits, err = readLimits(ctx, tx); err != nil {
		return Facts{}, err
	}
	if f.Versions, err = readVersions(ctx, tx, from, to, maxRows); err != nil {
		return Facts{}, err
	}
	return f, nil
}

// scan reads every row of a query into a slice through a scanner, refusing more than max rows. The error holds no driver text.
func scan[T any](ctx context.Context, tx pgx.Tx, max int, row func(pgx.Rows) (T, error), sql string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		if len(out) >= max {
			return nil, ErrTooManyRows
		}
		v, err := row(rows)
		if err != nil {
			return nil, ErrUnavailable
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		return nil, ErrUnavailable
	}
	return out, nil
}

func readActions(ctx context.Context, tx pgx.Tx, from, to, asOf time.Time, max int) ([]ActionFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (ActionFact, error) {
		var c ActionFact
		err := r.Scan(&c.ID, &c.Correlation, &c.State, &c.RequestedAt, &c.UpdatedAt, &c.Channel, &c.Capability, &c.PackVersion, &c.Mode, &c.FirstDecisionAt, &c.AllowIssuedAt, &c.HasGrant, &c.Receipts, &c.AllAchieved, &c.LatestUnknown,
			&c.FirstAchievedAt, &c.Approval, &c.ApprovalRequestedAt, &c.ApprovalAnsweredAt)
		return c, err
	}, `SELECT o_investigation_id, o_correlation_id, o_state, o_requested_at, o_updated_at, o_channel, o_capability, o_pack_version, o_mode, o_first_decision_at, o_allow_issued_at, o_has_grant, o_receipts, o_all_achieved,
		o_latest_unknown, o_first_achieved_at, o_approval, o_approval_requested_at, o_approval_answered_at FROM console_analytics_actions_t($1, $2, $3)`, from, to, asOf)
}

// requirement is what console_action_requirements_t says of one action (migration 0242).
type requirement struct {
	needsWrite *bool
	mode       *string
	differ     bool
}

// readRequirements puts the requirement of each action on its fact, in the same read-only transaction. An action the function does not name keeps the zero value: the Record does not say.
func readRequirements(ctx context.Context, tx pgx.Tx, from, to time.Time, max int, actions []ActionFact) error {
	type row struct {
		id string
		r  requirement
	}
	rows, err := scan(ctx, tx, max, func(r pgx.Rows) (row, error) {
		var x row
		err := r.Scan(&x.id, &x.r.needsWrite, &x.r.mode, &x.r.differ)
		return x, err
	}, `SELECT o_investigation_id, o_needs_write, o_recorded_mode, o_verdicts_differ FROM console_action_requirements_t($1, $2)`, from, to)
	if err != nil {
		return err
	}
	byID := make(map[string]requirement, len(rows))
	for _, x := range rows {
		byID[x.id] = x.r
	}
	for i := range actions {
		if r, ok := byID[actions[i].ID]; ok {
			actions[i].NeedsWrite, actions[i].RecordedMode, actions[i].VerdictsDiffer = r.needsWrite, r.mode, r.differ
		}
	}
	return nil
}

func readDecisions(ctx context.Context, tx pgx.Tx, from, to time.Time, max int) ([]DecisionFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (DecisionFact, error) {
		var d DecisionFact
		err := r.Scan(&d.ID, &d.Correlation, &d.CreatedAt, &d.Outcome, &d.Reasons, &d.PackVersion, &d.Capability, &d.Channel, &d.Mode, &d.SLAPhase)
		return d, err
	}, `SELECT o_decision_id, o_correlation_id, o_created_at, o_outcome, o_reasons, o_pack_version, o_capability, o_channel, o_mode, o_sla_phase FROM console_decisions_t($1, $2)`, from, to)
}

func readReceipts(ctx context.Context, tx pgx.Tx, from, to time.Time, max int) ([]ReceiptFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (ReceiptFact, error) {
		var x ReceiptFact
		err := r.Scan(&x.ID, &x.State, &x.Action, &x.DispatchedAt, &x.LatestVerdict, &x.LatestVerifiedAt, &x.UnknownAt, &x.Capability, &x.Channel, &x.PackVersion, &x.Mode)
		return x, err
	}, `SELECT o_receipt_id, o_state, o_action, o_dispatched_at, o_latest_verdict, o_latest_verified_at, o_unknown_at, o_capability, o_channel, o_pack_version, o_mode FROM console_receipts_t($1, $2)`, from, to)
}

func readApprovals(ctx context.Context, tx pgx.Tx, from, to, asOf time.Time, max int) ([]ApprovalFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (ApprovalFact, error) {
		var a ApprovalFact
		err := r.Scan(&a.ID, &a.RequestedAt, &a.ExpiresAt, &a.State, &a.AnsweredAt, &a.Capability, &a.Channel, &a.PackVersion, &a.Mode)
		return a, err
	}, `SELECT o_request_id, o_requested_at, o_expires_at, o_state, o_answered_at, o_capability, o_channel, o_pack_version, o_mode FROM console_approvals_t($1, $2, $3)`, from, to, asOf)
}

func readHandoffs(ctx context.Context, tx pgx.Tx, from, to time.Time, max int) ([]HandoffFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (HandoffFact, error) {
		var h HandoffFact
		var mode *string
		err := r.Scan(&h.At, &mode, &h.OpenedAt, &h.Capability, &h.Channel, &h.PackVersion)
		if mode != nil {
			h.Mode = *mode
		}
		return h, err
	}, `SELECT o_at, o_mode, o_opened_at, o_capability, o_channel, o_pack_version FROM console_handoff_facts_t($1, $2)`, from, to)
}

func readExposure(ctx context.Context, tx pgx.Tx, from, to time.Time, max int) ([]ExposureFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (ExposureFact, error) {
		var e ExposureFact
		err := r.Scan(&e.Unit, &e.Magnitude, &e.Released, &e.AchievedAt, &e.Capability, &e.Channel, &e.Pack, &e.Mode)
		return e, err
	}, `SELECT o_unit, o_magnitude, o_released, o_achieved_at, o_capability, o_channel, o_pack_version, o_mode FROM console_exposure_t($1, $2)`, from, to)
}

func readLimits(ctx context.Context, tx pgx.Tx) ([]LimitFact, int64, error) {
	rows, err := tx.Query(ctx, `SELECT o_unit, o_limit, o_other_units FROM console_exposure_limits_t()`)
	if err != nil {
		return nil, 0, ErrUnavailable
	}
	defer rows.Close()
	var out []LimitFact
	var other int64
	for rows.Next() {
		var unit *string
		var limit *int64
		if err := rows.Scan(&unit, &limit, &other); err != nil {
			return nil, 0, ErrUnavailable
		}
		if unit != nil && limit != nil { // a row with no unit only carries the count of envelopes that are not money
			out = append(out, LimitFact{Unit: *unit, Limit: *limit})
		}
	}
	if rows.Err() != nil {
		return nil, 0, ErrUnavailable
	}
	return out, other, nil
}

func readVersions(ctx context.Context, tx pgx.Tx, from, to time.Time, max int) ([]VersionFact, error) {
	return scan(ctx, tx, max, func(r pgx.Rows) (VersionFact, error) {
		var v VersionFact
		err := r.Scan(&v.At, &v.Kind, &v.Capability, &v.ModeWord)
		return v, err
	}, `SELECT o_at, o_kind, o_capability, o_mode_word FROM console_versions_t($1, $2)`, from, to)
}
