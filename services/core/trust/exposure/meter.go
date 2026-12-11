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
	grantRe       = regexp.MustCompile(`^[A-Za-z0-9_.:@-]{1,128}$`) // the shape the database accepts for a grant id (migration 0068)
)

// Reason is why a reservation is released: the closed set of exposure_release (migration 0068) and of the EXPOSURE_RELEASED payload.
type Reason string

// The reasons (A893, A1130): the post-remedy watch closed with no late success; the remedy was undone with CORRECTION_CONFIRMED (built, never called by the Driver, A1131); or the grant
// the room was reserved for expired unspent. A confirmed remedy alone releases nothing (A1113). GrantExpired and GrantVoided are released by ReleaseExpiredGrant only (the reason follows the grant's own status, A1182): a ReleaseRequest with either is ErrRequest,
// and the database function refuses it too.
const (
	WatchClosed  Reason = "WATCH_CLOSED"
	RemedyUndone Reason = "REMEDY_UNDONE"
	GrantExpired Reason = "GRANT_EXPIRED"
	GrantVoided  Reason = "GRANT_VOIDED" // A1182: the room of a grant that Execution voided; released by ReleaseExpiredGrant only, like GrantExpired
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
	// Recheck, when set, runs inside the release transaction after it holds the Record's chain head and before the meter's function is called (A1129). A non-nil error stops the release: nothing
	// is released and nothing is written, and the error is the call's. The Driver sets it to a re-read of the verified Record, so that no incident can be appended between that read and the release.
	Recheck func(ctx context.Context) error
}

// ExpireGrantRequest expires one unspent grant and gives its decision's room back when no other grant of the decision holds it (A1130). Now is Trust's clock: a grant is expired when its
// expiry is at or before it.
type ExpireGrantRequest struct {
	TenantID      string
	CorrelationID string // the grant's own correlation: the event it may write joins the decision's chain of causes
	GrantID       string
	Now           time.Time
}

// LateRequest records the realised magnitude of an incident against a decision. Unit and Magnitude are the FULL realised exposure of the incident Outcome opened; Trust records the excess over
// the reservation (A1134). When the decision holds a reservation, the unit must be its unit.
type LateRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	IncidentID    string
	Unit          string
	Magnitude     int64
}

// Result is the meter as the function returned it, and the event the call wrote. A replay (the database already held the row) writes no event: Replayed is true and EventID is empty. Used may
// stand above Limit: a real effect is recorded past the cap (A1134), and a new reservation is then refused. Excess is the magnitude a late success added to the meter.
type Result struct {
	Used     int64
	Limit    int64
	Excess   int64
	EventID  string
	Replayed bool
}

// ExpiryResult is the answer of ReleaseExpiredGrant. GrantExpired is true when this call moved the grant to EXPIRED, RoomReleased when it released the decision's room (and wrote the event); a
// replay on an EXPIRED grant has both false and Replayed true.
type ExpiryResult struct {
	Result
	DecisionID   string
	GrantExpired bool
	RoomReleased bool
}

// Meter calls the exposure functions of migrations 0063 and 0068 on Trust's own login (trust_rw) and appends the matching event as core-trust in the same transaction. The Record comes first: when the append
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
	return m.readyIn(ctx)
}

// readyIn is ready for a call inside the caller's transaction: the caller owns the transaction, so only the appender and the deadline are the Meter's.
func (m *Meter) readyIn(ctx context.Context) error {
	if m == nil || m.Rec == nil {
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

func (r ExpireGrantRequest) validate() error {
	if !chain.ValidTenantID(r.TenantID) || !correlationRe.MatchString(r.CorrelationID) || !grantRe.MatchString(r.GrantID) || r.Now.IsZero() {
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
	return own(ctx, m, func(tx pgx.Tx) (Result, error) { return m.ReserveIn(ctx, tx, r) })
}

// Release gives room back in its own transaction: EXPOSURE_RELEASED.
func (m *Meter) Release(ctx context.Context, r ReleaseRequest) (Result, error) {
	return own(ctx, m, func(tx pgx.Tx) (Result, error) { return m.ReleaseIn(ctx, tx, r) })
}

// RecordLate records the realised magnitude of an incident in its own transaction: EXPOSURE_RECORDED for the excess over the reservation, when there is one (A1134). The room stays taken.
func (m *Meter) RecordLate(ctx context.Context, r LateRequest) (Result, error) {
	return own(ctx, m, func(tx pgx.Tx) (Result, error) { return m.RecordLateIn(ctx, tx, r) })
}

// ReleaseExpiredGrant expires one unspent grant in its own transaction and, when no other grant of its decision is spent or live, gives the decision's room back: EXPOSURE_RELEASED with the
// reason GRANT_EXPIRED (A1130).
func (m *Meter) ReleaseExpiredGrant(ctx context.Context, r ExpireGrantRequest) (ExpiryResult, error) {
	return own(ctx, m, func(tx pgx.Tx) (ExpiryResult, error) { return m.ReleaseExpiredGrantIn(ctx, tx, r) })
}

// lockHead takes the Record's chain head for the transaction (the append takes it again, which is free in the same transaction). Every call of the Meter takes it BEFORE the meter's own
// advisory lock, so that the order is the same as in the decision's transaction, which holds the head from its first event: head, grant row, meter. No two transactions can then wait for each
// other (A1130). It also makes a transaction that holds the head the only one that can append to the tenant's Record, which A1129's re-check depends on.
func lockHead(ctx context.Context, tx pgx.Tx) error {
	var seq int64
	var hash string
	if err := tx.QueryRow(ctx, `SELECT seq, hash FROM record_lock_head_t()`).Scan(&seq, &hash); err != nil {
		return fmt.Errorf("%w: lock head: %w", ErrRecord, err)
	}
	return nil
}

// ReserveIn is Reserve inside the caller's transaction, which must be READ COMMITTED (the database refuses any other) and which the caller rolls back on any error: the function's row is in it
// when the append fails. The recorder calls it in the transaction that writes DECISION_MADE and the grants (A1130).
func (m *Meter) ReserveIn(ctx context.Context, tx pgx.Tx, r ReserveRequest) (Result, error) {
	if err := m.readyIn(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	if err := lockHead(ctx, tx); err != nil {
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

// ReleaseIn is Release inside the caller's transaction (see ReserveIn). Only WATCH_CLOSED and REMEDY_UNDONE are released here: the third reason has its own call.
func (m *Meter) ReleaseIn(ctx context.Context, tx pgx.Tx, r ReleaseRequest) (Result, error) {
	if err := m.readyIn(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	if err := lockHead(ctx, tx); err != nil {
		return Result{}, err
	}
	if r.Recheck != nil {
		if err := r.Recheck(ctx); err != nil {
			return Result{}, err
		}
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

// RecordLateIn is RecordLate inside the caller's transaction (see ReserveIn). The function counts the realised magnitude once per incident (INV-21) and answers the excess over the reservation
// it was covered by: max(0, realised - reserved) while the reservation is held and not released, the whole realised magnitude otherwise. The meter may stand over its cap afterwards. An excess of 0
// writes no event (EXPOSURE_RECORDED carries a magnitude of at least 1); the reservation is then only held late.
func (m *Meter) RecordLateIn(ctx context.Context, tx pgx.Tx, r LateRequest) (Result, error) {
	if err := m.readyIn(ctx); err != nil {
		return Result{}, err
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	if err := lockHead(ctx, tx); err != nil {
		return Result{}, err
	}
	held, err := reservationOf(ctx, tx, r.TenantID, r.DecisionID)
	switch {
	case err == nil && held.unit != r.Unit:
		return Result{}, ErrUnitMismatch // the database's own entry decides, never the caller's claim
	case err != nil && !errors.Is(err, ErrNoReservation):
		return Result{}, err
	}
	// A decision with no reservation has nothing covering its effect: the whole realised magnitude is the excess. A real effect is never refused for that (A1134).
	var res Result
	var written bool
	if err := tx.QueryRow(ctx, `SELECT used_magnitude, limit_magnitude, excess_magnitude, written FROM exposure_record_realised($1, $2, $3, $4)`,
		r.DecisionID, r.IncidentID, r.Unit, r.Magnitude).Scan(&res.Used, &res.Limit, &res.Excess, &written); err != nil {
		return Result{}, refusal(err)
	}
	if !written {
		res.Replayed = true
		return res, nil
	}
	if res.Excess == 0 {
		return res, nil
	}
	res.EventID, err = m.append(ctx, tx, r.TenantID, r.CorrelationID, eventRecorded, r.DecisionID, contracts.RecordEventV4ExposureRecordedPayload{
		DecisionId: contracts.CommonV1DecisionId(r.DecisionID), Unit: contracts.RecordEventV4ExposureUnit(r.Unit), Magnitude: res.Excess, UsedMagnitude: res.Used, LimitMagnitude: res.Limit,
		IncidentId: contracts.RecordEventV4IncidentId(r.IncidentID)})
	return res, err
}

// ReleaseExpiredGrantIn is ReleaseExpiredGrant inside the caller's transaction (see ReserveIn). One call of the database function takes the grant's row lock, refuses a grant that is spent, not yet
// expired or not the tenant's, moves it to EXPIRED and releases the decision's reservation when no other grant of the decision is spent or still live and no late success is held. The grant moves
// and the room comes back together with the event, or not at all (EC-E16).
func (m *Meter) ReleaseExpiredGrantIn(ctx context.Context, tx pgx.Tx, r ExpireGrantRequest) (ExpiryResult, error) {
	if err := m.readyIn(ctx); err != nil {
		return ExpiryResult{}, err
	}
	if err := r.validate(); err != nil {
		return ExpiryResult{}, err
	}
	if err := lockHead(ctx, tx); err != nil {
		return ExpiryResult{}, err
	}
	var out ExpiryResult
	var unit *string
	var magnitude, used, limit *int64
	if err := tx.QueryRow(ctx, `SELECT decision_id, unit, magnitude, used_magnitude, limit_magnitude, grant_expired, room_released FROM exposure_release_expired_grant($1, $2)`,
		r.GrantID, r.Now.UTC()).Scan(&out.DecisionID, &unit, &magnitude, &used, &limit, &out.GrantExpired, &out.RoomReleased); err != nil {
		return ExpiryResult{}, refusal(err)
	}
	if used != nil {
		out.Used = *used
	}
	if limit != nil {
		out.Limit = *limit
	}
	if !out.GrantExpired && !out.RoomReleased {
		out.Replayed = true
		return out, nil
	}
	if !out.RoomReleased {
		return out, nil // the grant is expired, and its room is not this call's to give back: no reservation, a spent sibling, a live one or a late success
	}
	if unit == nil || magnitude == nil {
		return ExpiryResult{}, fmt.Errorf("%sthe database released a room it did not describe", errPrefix)
	}
	// the reason is the one the database wrote in the same call (GRANT_VOIDED for a grant that Execution voided, GRANT_EXPIRED otherwise), read back from the row this transaction holds
	var stored string
	if err := tx.QueryRow(ctx, `SELECT reason FROM exposure_release WHERE tenant_id = $1 AND decision_id = $2`, r.TenantID, out.DecisionID).Scan(&stored); err != nil {
		return ExpiryResult{}, refusal(err)
	}
	var reason contracts.RecordEventV4ExposureReleasedPayloadReason
	switch Reason(stored) {
	case GrantExpired:
		reason = contracts.RecordEventV4ExposureReleasedPayloadReasonGRANTEXPIRED
	case GrantVoided:
		reason = contracts.RecordEventV4ExposureReleasedPayloadReasonGRANTVOIDED
	default:
		return ExpiryResult{}, fmt.Errorf("%sthe database released the room of an ended grant for the reason %q", errPrefix, stored)
	}
	var err error
	out.EventID, err = m.append(ctx, tx, r.TenantID, r.CorrelationID, eventReleased, out.DecisionID, contracts.RecordEventV4ExposureReleasedPayload{
		DecisionId: contracts.CommonV1DecisionId(out.DecisionID), Unit: contracts.RecordEventV4ExposureUnit(*unit), Magnitude: *magnitude,
		Reason: reason, UsedMagnitude: out.Used, LimitMagnitude: out.Limit})
	return out, err
}

// append writes the event as core-trust: no authenticated person caused it, so the actor is the emitter. The schema version is the one the contract table gives the type (A1136), never a literal here.
func (m *Meter) append(ctx context.Context, tx pgx.Tx, tenantID, correlationID, eventType, decisionID string, payload any) (string, error) {
	minor, ok := contracts.EventMinor(eventType)
	if !ok {
		return "", fmt.Errorf("%w: the contract table has no version for %s", ErrRecord, eventType)
	}
	stored, err := m.Rec.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: emitter, Actor: emitter, EventType: eventType, SchemaVersion: minor, ObjectRef: decisionID, Payload: payload})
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

// The two questions "did this very transaction insert the row?": a row of this transaction has its xid in xmin. The function that runs first is idempotent in the database (a replay counts once); this
// is how the Meter knows whether the call was a replay, so that the Record holds one event for the one fact, whatever races (INV-21). The transaction has the lock of the meter by then, so a second
// caller waits for the first to commit and then sees its row.
const (
	qEntryHere   = `SELECT EXISTS (SELECT 1 FROM exposure_entry x WHERE x.tenant_id = $1 AND x.decision_id = $2 AND x.xmin = pg_current_xact_id()::xid)`
	qReleaseHere = `SELECT EXISTS (SELECT 1 FROM exposure_release x WHERE x.tenant_id = $1 AND x.decision_id = $2 AND x.xmin = pg_current_xact_id()::xid)`
)

func insertedHere(ctx context.Context, tx pgx.Tx, query, tenantID, decisionID string) (bool, error) {
	var here bool
	if err := tx.QueryRow(ctx, query, tenantID, decisionID).Scan(&here); err != nil {
		return false, refusal(err)
	}
	return here, nil
}

// own runs fn in a READ COMMITTED transaction of the Meter's pool: any error rolls back (bounded by RollbackTimeout, which still runs when the caller's context has ended), a nil error commits.
func own[T any](ctx context.Context, m *Meter, fn func(pgx.Tx) (T, error)) (T, error) {
	var zero T
	if err := m.ready(ctx); err != nil {
		return zero, err
	}
	tx, err := m.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return zero, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	res, err := fn(tx)
	if err != nil {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.RollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rctx)
		return zero, err
	}
	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return res, nil
}
