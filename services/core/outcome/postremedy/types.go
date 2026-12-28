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

// The Record event types Outcome writes here, and the emitter that writes them (A1113).
const (
	EventWatchOpened    = "POST_REMEDY_WATCH_OPENED"
	EventWatchClosed    = "POST_REMEDY_WATCH_CLOSED"
	EventIncidentOpened = "INCIDENT_OPENED"
	// EventRead is the type of the first read of the original that a watch takes when it opens (record-event.v4 EffectFindingPayload).
	EventRead = "VERIFICATION_READ"
	Emitter   = "core-outcome"
)

// The answers of a find_effect read of the original (record-event.v4 EffectFindingPayload, finding_answer). Only a FOUND answer is a late success; the others leave the watch open.
const (
	AnswerFound               = "FOUND"
	AnswerAbsentAuthoritative = "ABSENT_AUTHORITATIVE"
	AnswerNotYetKnown         = "NOT_YET_KNOWN"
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

// FirstRead is the answer of find_effect for the ORIGINAL's key, taken by the composition when the remedy reached ACHIEVED and given to the watch as it opens (A1147). The writer believes nothing in it
// beyond its shape: it is written on the Record as a VERIFICATION_READ of core-outcome, and when it says FOUND the original's late success is already a fact, so the incident opens at once and the
// watch closes LATE_SUCCESS with the hash of this read, in the same transaction; the room is then never given back. There is no default: a watch with no first read is refused (ErrNoFirstRead).
type FirstRead struct {
	// CorrelationID is the original's correlation: the read is of the original's write.
	CorrelationID string
	// Answer is one of the three answers above.
	Answer string
	// Capability and TargetRef name the original's write as its DISPATCH_ATTEMPTED event does.
	Capability string
	TargetRef  string
	// AsOf is the instant the answer holds for. It may not be later than the writer's clock.
	AsOf time.Time
	// InFlightHorizonSeconds is the connector's in-flight horizon (its qualification record). nil is missing, and missing is a fault.
	InFlightHorizonSeconds *int64
	// Unit and Magnitude are the effect the original realised, integer minor units of the unit (1 to 2^53-1): required with FOUND and refused with any other answer. Outcome records the full
	// magnitude whether or not a reservation exists (A1134).
	Unit      string
	Magnitude int64
}

// OpenRequest opens the watch of one remedy. Every member comes from the caller: the remedy's decision, its slot and grant, the instant it was dispatched, the window and the first read of the original.
// The window is the pack's or the connector's qualification record's and has no default (AGENT-16).
type OpenRequest struct {
	TenantID      string
	CorrelationID string
	DecisionID    string
	SlotKey       string
	SlotEpoch     int64
	GrantID       string
	// The watch opens at the instant of its opening Record event, which the writer takes from its own clock (A1182); the request names no opening instant.
	// WindowMS is the length of the watch in milliseconds, the pack's `late_arrival_watch_ms` as it is (A1207 (10)). The writer adds it to the opening instant once and writes both times in the opening event; the database
	// copies them and never sees the window (A1217). nil, zero and negative are faults (ErrNoWindow).
	WindowMS *int64
	// FirstRead is required (ErrNoFirstRead): the watch never opens blind.
	FirstRead *FirstRead
}

// OpenResult is the watch as the Record holds it. Replayed is true when the watch was already open for the decision and nothing was written. FirstReadID and FirstReadEventID name the first read that was
// written with the watch, and Closed is set when that read found the original and the watch closed in the same transaction with LATE_SUCCESS.
type OpenResult struct {
	WatchID          string
	EventID          string
	OpensAt          time.Time
	ClosesAt         time.Time
	Replayed         bool
	FirstReadID      string
	FirstReadEventID string
	Closed           *CloseResult
}

// IncidentRequest opens the incident of one remedy's watch. Unit and Magnitude are the effect the original realised, as the caller read it: integer minor units of the unit, 1 to 2^53-1. They are
// recorded in full whether or not an exposure was reserved, and whether it was released since (A1134).
type IncidentRequest struct {
	TenantID      string
	CorrelationID string
	WatchID       string
	Unit          string
	Magnitude     int64
}

// IncidentResult is the incident as the Record holds it.
type IncidentResult struct {
	IncidentID string
	EventID    string
	OpenedAt   time.Time
}

// LateSuccess is the proof of a late success and the effect it realised. The finding is named, never carried: FindingID is the object_ref of the VERIFICATION_READ and FindingEventID that event's id. The
// writer reads the event from the verified Record and believes nothing in this struct but the two names. Unit and Magnitude are the realised effect in integer minor units of the unit (1 to 2^53-1), as
// the caller read it; they are recorded in full (A1134).
type LateSuccess struct {
	FindingID      string
	FindingEventID string
	Unit           string
	Magnitude      int64
}

// CloseRequest closes a watch. Late nil closes it with NO_LATE_SUCCESS, which is allowed only when the window is over, no finding says the original exists and no incident exists on the watch; Late set
// opens the incident and closes it with LATE_SUCCESS. CorrelationID is the remedy's.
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

// CloseResult is how the watch ended. Replayed is true when the watch was closed already: nothing was written, and the other members are the first close's. IncidentID, IncidentEventID and EvidenceHash
// are set for LATE_SUCCESS; the hash is the payload_hash of the chain row of the VERIFICATION_READ the late success rests on (A1133).
type CloseResult struct {
	WatchID         string
	Result          string
	EventID         string
	IncidentID      string
	IncidentEventID string
	EvidenceHash    string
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
	// ErrIncidentOnWatch: NO_LATE_SUCCESS is asked of a watch that has an incident. The watch closes with LATE_SUCCESS or stays open (A1129).
	ErrIncidentOnWatch = errors.New(errPrefix + "the watch has an incident, so it cannot close with no late success")
	// ErrNotOpen: an incident is asked of a watch that is not open (it closed, or closed meanwhile).
	ErrNotOpen = errors.New(errPrefix + "the watch is not open")
	// ErrNoFirstRead: a watch is asked to open with no first read of the original. There is no default for it (A1147).
	ErrNoFirstRead = errors.New(errPrefix + "the watch has no first read of the original: there is no default for it")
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
	packIDPattern      = `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`
	resourceRefPattern = `^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`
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
	packIDRe      = regexp.MustCompile(packIDPattern)
	resourceRefRe = regexp.MustCompile(resourceRefPattern)
)

// Patterns are the patterns the writer checks itself, by the name of the contract's definition.
func Patterns() map[string]string {
	return map[string]string{"TenantId": tenantPattern, "CorrelationId": correlationPattern, "DecisionId": decisionPattern, "GrantId": grantPattern, "PostRemedyWatchId": watchPattern,
		"IncidentId": incidentPattern, "SlotKey": slotKeyPattern, "ExposureUnit": unitPattern, "PackId": packIDPattern, "ResourceRef": resourceRefPattern}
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
