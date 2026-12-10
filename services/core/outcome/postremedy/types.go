package postremedy

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const errPrefix = "postremedy: "

// SchemaVersion is the record-event.v4 minor whose payloads these three events carry (A1114, REC-18; [REC] until a decision record adopts it, OD-P-184). The chain writer takes any v4 minor, and a
// 4.0 event of these types would carry no payload definition.
const SchemaVersion = "4.4"

// The Record event types Outcome writes here, and the emitter that writes them (A1113).
const (
	EventWatchOpened    = "POST_REMEDY_WATCH_OPENED"
	EventWatchClosed    = "POST_REMEDY_WATCH_CLOSED"
	EventIncidentOpened = "INCIDENT_OPENED"
	Emitter             = "core-outcome"
)

// IDSource makes the prefixed ULIDs of PERD 32.3 (the repository's generator, platform/ids).
type IDSource interface {
	ID(prefix string) (string, error)
}

// Writer writes the three events with their table rows. Every member is required (fail closed): New-less on purpose, as the stores are; each call checks the wiring before it reads or writes anything.
type Writer struct {
	// Pool is the tenant's outcome_rw login: the database takes the tenant from it (DEBT-04) and bounds what Outcome may call.
	Pool *pgxpool.Pool
	// Reader is the tenant's record_read login. The Record is read through it and verified from genesis before anything on it is believed.
	Reader chain.Queryer
	// Rec appends the events. Its clock is not used: every call pins the instant it read from Clock into the events it writes, so the event, the payload and the checks agree.
	Rec   *chain.Appender
	Clock clock.Clock
	IDs   IDSource
	// RollbackTimeout bounds the rollback after a failed write. It must be positive and is the deployment owner's to set (REQ-AGT-005): a writer without one refuses to write.
	RollbackTimeout time.Duration
}

// OpenRequest opens the watch of one remedy. Every member comes from the caller: the remedy's decision, its slot and grant, the instant it was dispatched and the window. The window is the pack's or the
// connector's qualification record's and has no default (AGENT-16).
type OpenRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	SlotKey       string
	SlotEpoch     int64
	GrantID       string
	OpensAt       time.Time
	// WindowSeconds is the length of the watch. nil, zero and negative are faults (ErrNoWindow).
	WindowSeconds *int64
}

// OpenResult is the watch as the Record holds it. Replayed is true when the watch was already open for the decision and nothing was written.
type OpenResult struct {
	WatchID  string
	EventID  string
	OpensAt  time.Time
	ClosesAt time.Time
	Replayed bool
}

// LateSuccess is the proof of a late success and the exposure it realised. The finding is named, never carried: FindingID is the read id of the VERIFICATION_READ and FindingEventID that event's id (the
// result of effectfinding's Writer). The writer reads both from the verified Record and from the slot finding, and believes nothing in this struct but the two names. Unit and Magnitude are the realised
// exposure in integer minor units of the unit; they must be the exposure Trust reserved for the remedy's decision (EXPOSURE_RESERVED on the Record), never a figure made up here.
type LateSuccess struct {
	FindingID      string
	FindingEventID string
	Unit           string
	Magnitude      int64
}

// CloseRequest closes a watch. Late nil closes it with NO_LATE_SUCCESS, which is allowed only when the window is over and no finding says the original exists; Late set closes it with LATE_SUCCESS and
// opens the incident. CorrelationID is the remedy's.
type CloseRequest struct {
	TenantID      string
	CorrelationID string
	WatchID       string
	Late          *LateSuccess
}

// Result values of a closed watch (the contract's `result`).
const (
	NoLateSuccess = "NO_LATE_SUCCESS"
	LateSuccessed = "LATE_SUCCESS"
)

// CloseResult is how the watch ended. Replayed is true when the watch was closed already: nothing was written, and the other members are the first close's. IncidentID and IncidentEventID are set for
// LATE_SUCCESS.
type CloseResult struct {
	WatchID         string
	Result          string
	EventID         string
	IncidentID      string
	IncidentEventID string
	ClosedAt        time.Time
	Replayed        bool
}

// Typed errors. Callers compare with errors.Is; a database refusal is classified by its SQLSTATE and never by its text.
var (
	// ErrConfig: the writer is not wired, or the call has no deadline. Nothing is read or written.
	ErrConfig = errors.New(errPrefix + "the writer is not wired, or the call has no deadline")
	// ErrRequest: a member of the request is missing or malformed. Nothing is written.
	ErrRequest = errors.New(errPrefix + "the request is not well formed")
	// ErrNoWindow: the watch window is missing or zero. It is pack data and has no default (AGENT-16).
	ErrNoWindow = errors.New(errPrefix + "the watch window is missing or zero: it is pack data and has no default")
	// ErrNoSuchWatch: the tenant has no such watch (a watch that was never opened is never closed).
	ErrNoSuchWatch = errors.New(errPrefix + "the tenant has no such watch")
	// ErrWindowOpen: NO_LATE_SUCCESS is asked before the watch window is over (the exposure is not given back early, A893).
	ErrWindowOpen = errors.New(errPrefix + "the watch window is not over")
	// ErrLateSuccessFound: NO_LATE_SUCCESS is asked while a finding says the original exists. The watch closes with LATE_SUCCESS or stays open.
	ErrLateSuccessFound = errors.New(errPrefix + "a finding says the original effect exists, so the watch cannot close with no late success")
	// ErrNoLateSuccess: the named finding does not prove a late success of this watch's slot.
	ErrNoLateSuccess = errors.New(errPrefix + "the named finding does not prove a late success of this watch")
	// ErrNotReserved: the unit or the magnitude is not the exposure Trust reserved for the remedy.
	ErrNotReserved = errors.New(errPrefix + "the unit and the magnitude are not the exposure reserved for the remedy")
	// ErrConflict: the decision has a watch already, and it is not this request's.
	ErrConflict = errors.New(errPrefix + "the decision has a watch already, with other members")
	// ErrClosedDifferently: the watch closed already, with another result than the one asked for.
	ErrClosedDifferently = errors.New(errPrefix + "the watch is closed already with another result")
	// ErrRecord: the Record event could not be appended. Nothing else was written (EC-E16).
	ErrRecord = errors.New(errPrefix + "the Record event could not be appended")
	// ErrUnreadableRecord: the tenant's Record could not be read or does not verify.
	ErrUnreadableRecord = errors.New(errPrefix + "the Record cannot be read as the tenant's verified chain")
	// ErrRefused: the database refused the call (SQLSTATE 23000: the slot, the grant, the window or the incident is not what a watch needs).
	ErrRefused = errors.New(errPrefix + "the database refused the call")
	// ErrNoTenant: the login is bound to no tenant (SQLSTATE 42501).
	ErrNoTenant = errors.New(errPrefix + "the login is bound to no tenant, or may not call the function")
	// ErrMalformed: the database refused a member as malformed (SQLSTATE 23514).
	ErrMalformed = errors.New(errPrefix + "the database refused a member as malformed")
)

// The patterns of the contract (record-event.v4 and common) that the generated types do not check: they check closed objects, not the strings in them. A test holds each equal to the contract.
const (
	tenantPattern      = `^ten_[0-9A-Za-z]{2,32}$`
	correlationPattern = `^corr_[0-9A-Za-z]{2,32}$`
	decisionPattern    = `^dec_[0-9A-Za-z]{2,32}$`
	grantPattern       = `^grt_[0-9A-Za-z]{2,32}$`
	watchPattern       = `^prw_[0-9A-Za-z]{2,32}$`
	incidentPattern    = `^inc_[0-9A-Za-z]{2,32}$`
	slotKeyPattern     = `^[A-Za-z0-9_.:|-]{1,200}$`
	unitPattern        = `^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$`
	findingPattern     = `^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`
	eventIDPattern     = `^recev_[0-9A-Za-z_]{2,64}$`
)

var (
	tenantRe      = regexp.MustCompile(tenantPattern)
	correlationRe = regexp.MustCompile(correlationPattern)
	decisionRe    = regexp.MustCompile(decisionPattern)
	grantRe       = regexp.MustCompile(grantPattern)
	watchRe       = regexp.MustCompile(watchPattern)
	incidentRe    = regexp.MustCompile(incidentPattern)
	slotKeyRe     = regexp.MustCompile(slotKeyPattern)
	unitRe        = regexp.MustCompile(unitPattern)
	findingRe     = regexp.MustCompile(findingPattern)
	eventIDRe     = regexp.MustCompile(eventIDPattern)
)

// Patterns are the patterns the writer checks itself, by the name of the contract's definition.
func Patterns() map[string]string {
	return map[string]string{"TenantId": tenantPattern, "CorrelationId": correlationPattern, "DecisionId": decisionPattern, "GrantId": grantPattern, "PostRemedyWatchId": watchPattern,
		"IncidentId": incidentPattern, "SlotKey": slotKeyPattern, "ExposureUnit": unitPattern}
}

// maxMagnitudeText is the largest integer the contracts carry (2^53-1); the payload of an incident takes 1 to this. It is compared as text, so that no numeric literal is read as a threshold.
const maxMagnitudeText = "9007199254740991"

// magnitudeInRange reports whether m is an integer of 1 to 2^53-1.
func magnitudeInRange(m int64) bool {
	if m < 1 {
		return false
	}
	s := fmt.Sprint(m)
	return len(s) < len(maxMagnitudeText) || (len(s) == len(maxMagnitudeText) && s <= maxMagnitudeText)
}

// timestampLayout is the contract's Timestamp in UTC to the millisecond, the precision of the Record's own instants.
const timestampLayout = "2006-01-02T15:04:05.000Z"
