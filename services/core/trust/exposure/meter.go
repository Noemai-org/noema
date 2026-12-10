package exposure

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitter = "core-trust"

	eventReserved = "EXPOSURE_RESERVED"
	eventReleased = "EXPOSURE_RELEASED"
	eventRecorded = "EXPOSURE_RECORDED"
)

// The shapes of the identifiers a request names (common.v1 DecisionId, CorrelationId; record-event.v4 IncidentId and ExposureUnit, money.v2). The database checks them again; a malformed one never
// reaches it.
var (
	correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	decisionRe    = regexp.MustCompile(`^dec_[0-9A-Za-z]{2,32}$`)
	incidentRe    = regexp.MustCompile(`^inc_[0-9A-Za-z]{2,32}$`)
	unitRe        = regexp.MustCompile(`^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$`)
)

// Reason is why a reservation is released: the closed set of exposure_release (migration 0063) and of the EXPOSURE_RELEASED payload.
type Reason string

// The two reasons (A893): the post-remedy watch closed with no late success, or the remedy was undone with CORRECTION_CONFIRMED. A confirmed remedy alone releases nothing (A1113).
const (
	WatchClosed  Reason = "WATCH_CLOSED"
	RemedyUndone Reason = "REMEDY_UNDONE"
)

// ReserveRequest asks the meter for room for one ALLOW decision. The tenant is the database login's own; TenantID is what the Record event names, and the database refuses an event of another tenant.
type ReserveRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	Unit          string // a pack unit: the meter is keyed by (tenant, unit)
	Magnitude     int64  // an integer of at least 1 in the unit; the database bounds it above
}

// ReleaseRequest gives a reservation's room back. The unit and the magnitude of the event are the reservation's own, read from the meter's table in the same transaction.
type ReleaseRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	Reason        Reason
}

// LateRequest records a late success against a reservation. Unit and Magnitude are the realised exposure of the incident Outcome opened; the unit must be the reservation's.
type LateRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	IncidentID    string
	Unit          string
	Magnitude     int64
}

// Result is the meter as the function returned it, and the event the call wrote. A replay (the database already held the row) writes no event: Replayed is true and EventID is empty.
type Result struct {
	Used     int64
	Limit    int64
	EventID  string
	Replayed bool
}

// Meter calls the exposure functions of migration 0063 on Trust's own login (trust_rw) and appends the matching event as core-trust in the same transaction. The Record comes first: when the append
// fails, the call fails and the change of the meter is rolled back with the transaction (PERD 32.4, EC-E16). The function runs first only because the payload carries what it returns.
type Meter struct {
	Pool *pgxpool.Pool // the tenant's trust_rw login: the database takes the tenant from it
	Rec  *chain.Appender
	// RollbackTimeout bounds the rollback of a failed transaction after the caller's context has ended. It comes from configuration and has no default.
	RollbackTimeout time.Duration
}

// ready checks the wiring and the deadline. A Meter that is not fully wired writes nothing.
func (m *Meter) ready(ctx context.Context) error {
	if m == nil || m.Pool == nil || m.Rec == nil || m.RollbackTimeout <= 0 {
		return ErrConfig
	}
	if _, ok := ctx.Deadline(); !ok {
		return ErrConfig
	}
	return nil
}

func (r ReserveRequest) validate() error {
	if !chain.ValidTenantID(r.TenantID) || !correlationRe.MatchString(r.CorrelationID) || !decisionRe.MatchString(r.DecisionID) || !unitRe.MatchString(r.Unit) || r.Magnitude < 1 {
		return ErrRequest
	}
	return nil
}

func (r ReleaseRequest) validate() error {
	if !chain.ValidTenantID(r.TenantID) || !correlationRe.MatchString(r.CorrelationID) || !decisionRe.MatchString(r.DecisionID) || (r.Reason != WatchClosed && r.Reason != RemedyUndone) {
		return ErrRequest
	}
	return nil
}

func (r LateRequest) validate() error {
	if !chain.ValidTenantID(r.TenantID) || !correlationRe.MatchString(r.CorrelationID) || !decisionRe.MatchString(r.DecisionID) || !incidentRe.MatchString(r.IncidentID) ||
		!unitRe.MatchString(r.Unit) || r.Magnitude < 1 {
		return ErrRequest
	}
	return nil
}

// Reserve takes room in its own READ COMMITTED transaction: EXPOSURE_RESERVED with the function's used and limit (A879, A912). A reservation past the envelope, with no envelope, or that does not rest
// on the tenant's ALLOW decision is its typed error and writes no event.
func (m *Meter) Reserve(ctx context.Context, r ReserveRequest) (Result, error) {
	return m.own(ctx, func(tx pgx.Tx) (Result, error) { return m.ReserveIn(ctx, tx, r) })
}

// Release gives room back in its own transaction: EXPOSURE_RELEASED.
func (m *Meter) Release(ctx context.Context, r ReleaseRequest) (Result, error) {
	return m.own(ctx, func(tx pgx.Tx) (Result, error) { return m.ReleaseIn(ctx, tx, r) })
}

// RecordLate records a late success in its own transaction: EXPOSURE_RECORDED. The room stays taken.
func (m *Meter) RecordLate(ctx context.Context, r LateRequest) (Result, error) {
	return m.own(ctx, func(tx pgx.Tx) (Result, error) { return m.RecordLateIn(ctx, tx, r) })
}

// ReserveIn is Reserve inside the caller's transaction, which must be READ COMMITTED (the database refuses any other) and which the caller rolls back on any error: the function's row is in it
// when the append fails.
func (m *Meter) ReserveIn(ctx context.Context, tx pgx.Tx, r ReserveRequest) (Result, error) {
	if err := m.ready(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	var res Result
	if err := tx.QueryRow(ctx, `SELECT used_magnitude, limit_magnitude FROM exposure_reserve($1, $2, $3)`, r.Unit, r.Magnitude, r.DecisionID).Scan(&res.Used, &res.Limit); err != nil {
		return Result{}, refusal(err)
	}
	fresh, err := insertedHere(ctx, tx, qEntryHere, r.TenantID, r.DecisionID)
	if err != nil {
		return Result{}, err
	}
	if !fresh {
		res.Replayed = true // the database counted it once already, and the Record holds its event
		return res, nil
	}
	res.EventID, err = m.append(ctx, tx, r.TenantID, r.CorrelationID, eventReserved, r.DecisionID, contracts.RecordEventV4ExposureReservedPayload{
		DecisionId: contracts.CommonV1DecisionId(r.DecisionID), Unit: contracts.RecordEventV4ExposureUnit(r.Unit), Magnitude: r.Magnitude, UsedMagnitude: res.Used, LimitMagnitude: res.Limit})
	return res, err
}

// ReleaseIn is Release inside the caller's transaction (see ReserveIn).
func (m *Meter) ReleaseIn(ctx context.Context, tx pgx.Tx, r ReleaseRequest) (Result, error) {
	if err := m.ready(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	held, err := reservationOf(ctx, tx, r.TenantID, r.DecisionID)
	if err != nil {
		return Result{}, err
	}
	var res Result
	if err := tx.QueryRow(ctx, `SELECT used_magnitude, limit_magnitude FROM exposure_release($1, $2)`, r.DecisionID, string(r.Reason)).Scan(&res.Used, &res.Limit); err != nil {
		return Result{}, refusal(err)
	}
	fresh, err := insertedHere(ctx, tx, qReleaseHere, r.TenantID, r.DecisionID)
	if err != nil {
		return Result{}, err
	}
	if !fresh {
		res.Replayed = true
		return res, nil
	}
	res.EventID, err = m.append(ctx, tx, r.TenantID, r.CorrelationID, eventReleased, r.DecisionID, contracts.RecordEventV4ExposureReleasedPayload{
		DecisionId: contracts.CommonV1DecisionId(r.DecisionID), Unit: contracts.RecordEventV4ExposureUnit(held.unit), Magnitude: held.magnitude,
		Reason: contracts.RecordEventV4ExposureReleasedPayloadReason(r.Reason), UsedMagnitude: res.Used, LimitMagnitude: res.Limit})
	return res, err
}

// RecordLateIn is RecordLate inside the caller's transaction (see ReserveIn).
func (m *Meter) RecordLateIn(ctx context.Context, tx pgx.Tx, r LateRequest) (Result, error) {
	if err := m.ready(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	held, err := reservationOf(ctx, tx, r.TenantID, r.DecisionID)
	if err != nil {
		return Result{}, err
	}
	if held.unit != r.Unit {
		return Result{}, ErrUnitMismatch
	}
	var res Result
	if err := tx.QueryRow(ctx, `SELECT used_magnitude, limit_magnitude FROM exposure_record_late($1)`, r.DecisionID).Scan(&res.Used, &res.Limit); err != nil {
		return Result{}, refusal(err)
	}
	fresh, err := insertedHere(ctx, tx, qLateHere, r.TenantID, r.DecisionID)
	if err != nil {
		return Result{}, err
	}
	if !fresh {
		res.Replayed = true
		return res, nil
	}
	res.EventID, err = m.append(ctx, tx, r.TenantID, r.CorrelationID, eventRecorded, r.DecisionID, contracts.RecordEventV4ExposureRecordedPayload{
		DecisionId: contracts.CommonV1DecisionId(r.DecisionID), Unit: contracts.RecordEventV4ExposureUnit(r.Unit), Magnitude: r.Magnitude, UsedMagnitude: res.Used, LimitMagnitude: res.Limit,
		IncidentId: contracts.RecordEventV4IncidentId(r.IncidentID)})
	return res, err
}

// append writes the event as core-trust: no authenticated person caused it, so the actor is the emitter. The schema version is empty: the writer gives a type only record-event.v4 has "4.0".
func (m *Meter) append(ctx context.Context, tx pgx.Tx, tenantID, correlationID, eventType, decisionID string, payload any) (string, error) {
	stored, err := m.Rec.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: decisionID, Payload: payload})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrRecord, err)
	}
	return stored.EventID, nil
}

// held is a reservation as the meter's own table holds it: the unit and the magnitude of the event are never the caller's claim.
type held struct {
	unit      string
	magnitude int64
}

func reservationOf(ctx context.Context, tx pgx.Tx, tenantID, decisionID string) (held, error) {
	var h held
	err := tx.QueryRow(ctx, `SELECT unit, magnitude FROM exposure_entry WHERE tenant_id = $1 AND decision_id = $2`, tenantID, decisionID).Scan(&h.unit, &h.magnitude)
	if errors.Is(err, pgx.ErrNoRows) {
		return held{}, ErrNoReservation
	}
	if err != nil {
		return held{}, refusal(err)
	}
	return h, nil
}

// The three questions "did this very transaction insert the row?": a row of this transaction has its xid in xmin. The function that runs first is idempotent in the database (a replay counts once); this
// is how the Meter knows whether the call was a replay, so that the Record holds one event for the one fact, whatever races (INV-21). The transaction has the lock of the meter by then, so a second
// caller waits for the first to commit and then sees its row.
const (
	qEntryHere   = `SELECT EXISTS (SELECT 1 FROM exposure_entry x WHERE x.tenant_id = $1 AND x.decision_id = $2 AND x.xmin = pg_current_xact_id()::xid)`
	qReleaseHere = `SELECT EXISTS (SELECT 1 FROM exposure_release x WHERE x.tenant_id = $1 AND x.decision_id = $2 AND x.xmin = pg_current_xact_id()::xid)`
	qLateHere    = `SELECT EXISTS (SELECT 1 FROM exposure_late_success x WHERE x.tenant_id = $1 AND x.decision_id = $2 AND x.xmin = pg_current_xact_id()::xid)`
)

func insertedHere(ctx context.Context, tx pgx.Tx, query, tenantID, decisionID string) (bool, error) {
	var here bool
	if err := tx.QueryRow(ctx, query, tenantID, decisionID).Scan(&here); err != nil {
		return false, refusal(err)
	}
	return here, nil
}

// own runs fn in a READ COMMITTED transaction of the Meter's pool: any error rolls back (bounded by RollbackTimeout, which still runs when the caller's context has ended), a nil error commits.
func (m *Meter) own(ctx context.Context, fn func(pgx.Tx) (Result, error)) (Result, error) {
	if err := m.ready(ctx); err != nil {
		return Result{}, err
	}
	tx, err := m.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Result{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	res, err := fn(tx)
	if err != nil {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.RollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rctx)
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return res, nil
}
