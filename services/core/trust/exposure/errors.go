package exposure

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

const errPrefix = "exposure: "

// Errors of the Meter and the Driver. Callers compare with errors.Is. The refusals of the meter's functions are classified by their SQLSTATE and by nothing else (migrations 0052, 0061, 0063 and 0065).
var (
	// ErrConfig is returned for a Meter or a Driver that is not wired, and for a call whose context has no deadline. Nothing is written.
	ErrConfig = errors.New(errPrefix + "the meter is not wired, or the call has no deadline")
	// ErrRequest is returned for a request with a malformed or missing member. Nothing is written.
	ErrRequest = errors.New(errPrefix + "the request is not valid")
	// ErrRecord is returned when the Record event could not be appended. The meter's change was made in the same transaction and is rolled back with it (EC-E16).
	ErrRecord = errors.New(errPrefix + "the Record event could not be appended")
	// ErrEnvelopeExceeded is returned when the reservation would take the meter past its envelope (SQLSTATE 23X01; INV-32).
	ErrEnvelopeExceeded = errors.New(errPrefix + "the reservation would take the meter past its envelope")
	// ErrNoEnvelope is returned when the tenant has no envelope in the unit: an unreadable meter is not eligible (23X02).
	ErrNoEnvelope = errors.New(errPrefix + "the tenant has no envelope in this unit")
	// ErrNoReservation is returned when no reservation of this decision exists for the tenant (23X03).
	ErrNoReservation = errors.New(errPrefix + "no such reservation for this tenant")
	// ErrLateSuccessRecorded is returned when a release for WATCH_CLOSED meets a recorded late success: the watch did not close with none (23X04).
	ErrLateSuccessRecorded = errors.New(errPrefix + "a late success is recorded, so the watch did not close with none")
	// ErrAlreadyReleased is returned when a late success is recorded for a reservation that was already released (23X05): escalated, not absorbed (A893).
	ErrAlreadyReleased = errors.New(errPrefix + "the reservation was already released")
	// ErrReleasedReplay is returned when the spend of a released reservation is replayed: no room is held for it (23X06).
	ErrReleasedReplay = errors.New(errPrefix + "the reservation of this decision was released, so no room is held for it")
	// ErrNotAllowDecision is returned when a new reservation does not rest on an ALLOW decision of the tenant (23X07).
	ErrNotAllowDecision = errors.New(errPrefix + "the decision is not an ALLOW decision of this tenant")
	// ErrNotReadCommitted is returned when the transaction is not READ COMMITTED: the no-overrun guarantee needs it (SQLSTATE 25000).
	ErrNotReadCommitted = errors.New(errPrefix + "the meter is only safe in a READ COMMITTED transaction")
	// ErrNoTenant is returned when the database login is bound to no tenant (SQLSTATE 42501).
	ErrNoTenant = errors.New(errPrefix + "the login is bound to no tenant")
	// ErrMalformed is returned when the database refuses a unit, a magnitude or a decision as malformed (SQLSTATE 23514).
	ErrMalformed = errors.New(errPrefix + "the database refused the unit, the magnitude or the decision as malformed")
	// ErrConflict is returned when the decision was reserved with another magnitude or unit, or released for another reason (SQLSTATE 23505).
	ErrConflict = errors.New(errPrefix + "the decision was already reserved or released differently")
	// ErrUnitMismatch is returned when a late success names another unit than the reservation holds: the database's own entry decides, never the caller's claim.
	ErrUnitMismatch = errors.New(errPrefix + "the unit is not the reservation's unit")
	// ErrNoGrant is returned when the tenant has no such grant (23X08): another tenant's grant is the same answer.
	ErrNoGrant = errors.New(errPrefix + "the tenant has no such grant")
	// ErrGrantNotExpirable is returned when a grant is spent, void, or has not reached its expiry (23X09): only an unspent grant at or past its expiry is expired.
	ErrGrantNotExpirable = errors.New(errPrefix + "the grant has not expired, or was spent")
	// ErrIncidentOnWatch is returned when the verified Record holds an INCIDENT_OPENED of core-outcome for a decision whose watch a POST_REMEDY_WATCH_CLOSED{NO_LATE_SUCCESS} closes (A1129): the close
	// contradicts the Record, so nothing is released. It is escalated on every run, not absorbed.
	ErrIncidentOnWatch = errors.New(errPrefix + "the Record holds an incident on this watch, so the close with no late success releases nothing")
	// ErrIncomplete is returned for a close of a watch that Trust cannot turn into an exposure event: a late success with no incident named, or one whose incident is another decision's.
	ErrIncomplete = errors.New(errPrefix + "the watch event does not name what an exposure event needs")
	// ErrMalformedEvent is returned for an event on the Record that is not the contract's payload.
	ErrMalformedEvent = errors.New(errPrefix + "an event on the Record is not the contract's payload")
	// ErrUnreadableRecord is returned when the tenant's Record cannot be read or does not verify.
	ErrUnreadableRecord = errors.New(errPrefix + "the Record cannot be read as the tenant's verified chain")
)

// byCode maps the SQLSTATE of a refusal of the meter's functions to its typed error (0052, 0061, 0063, 0065). No message is read.
var byCode = map[string]error{
	"23X01": ErrEnvelopeExceeded,
	"23X02": ErrNoEnvelope,
	"23X03": ErrNoReservation,
	"23X04": ErrLateSuccessRecorded,
	"23X05": ErrAlreadyReleased,
	"23X06": ErrReleasedReplay,
	"23X07": ErrNotAllowDecision,
	"23X08": ErrNoGrant,
	"23X09": ErrGrantNotExpirable,
	"25000": ErrNotReadCommitted,
	"42501": ErrNoTenant,
	"23514": ErrMalformed,
	"23505": ErrConflict,
}

// refusal gives a database error its typed form. The cause is kept for the log, never matched; an error that is not a database error of a known code is wrapped as it is.
func refusal(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		if typed, ok := byCode[pe.Code]; ok {
			return fmt.Errorf("%w (SQLSTATE %s)", typed, pe.Code)
		}
	}
	return fmt.Errorf("%sthe database refused the call: %w", errPrefix, err)
}
