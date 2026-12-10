package slotsettle

import (
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	errPrefix = "slotsettle: "

	// writer is the emitter of the two events (A1113): Execution writes them, never Outcome and never Trust.
	writer = "core-execution"
	// outcomeWriter is the only emitter whose verdicts and findings Execution believes (INV-38).
	outcomeWriter = "core-outcome"

	// EventApplied and EventUnknown are the Record event types of the two moves (record-event.v4 minor 4.4).
	EventApplied = "EFFECT_SLOT_APPLIED"
	EventUnknown = "EFFECT_SLOT_UNKNOWN"
)

// The ids the payloads carry, as the contract's patterns write them (common.v1 GrantId, PackId, Id; common.v2 SlotKey). The generated types check the members of an object, not the strings in them; a test holds
// each pattern equal to the contract's.
const (
	grantIDPattern    = `^grt_[0-9A-Za-z]{2,32}$`
	packIDPattern     = `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`
	findingIDPattern  = `^[a-z]{2,6}_[0-9A-Za-z]{2,32}$`
	slotKeyPattern    = `^[A-Za-z0-9_.:|-]{1,200}$`
	correlationFormat = `^corr_[0-9A-Za-z]{2,32}$`
)

var (
	grantIDRe     = regexp.MustCompile(grantIDPattern)
	packIDRe      = regexp.MustCompile(packIDPattern)
	findingIDRe   = regexp.MustCompile(findingIDPattern)
	slotKeyRe     = regexp.MustCompile(slotKeyPattern)
	correlationRe = regexp.MustCompile(correlationFormat)
)

// Patterns are the patterns of the contract the package checks itself, by their name in the contract.
func Patterns() map[string]string {
	return map[string]string{"GrantId": grantIDPattern, "PackId": packIDPattern, "Id": findingIDPattern, "SlotKey": slotKeyPattern}
}

// To is the state a slot is moved to.
type To string

// The two moves Execution makes.
const (
	ToApplied To = "APPLIED"
	ToUnknown To = "UNKNOWN"
)

// Reason says why a slot was left as it is. It is a closed set of words, never free text.
type Reason string

// The reasons a slot is left alone. None of them is an error: silence, a not-yet-known answer and an absence all leave the slot held (AGENT-07, INV-37).
const (
	// ReasonNoVerdict: Outcome has said nothing about the write of the slot's holding grant.
	ReasonNoVerdict Reason = "NO_VERDICT"
	// ReasonVerdictNotSettling: the verdict is none of the two that move a slot (ACHIEVED with a finding, UNKNOWN).
	ReasonVerdictNotSettling Reason = "VERDICT_NOT_SETTLING"
	// ReasonNoFoundFinding: the verdict is ACHIEVED but no Outcome finding of this slot reads the effect FOUND, so there is nothing to settle on.
	ReasonNoFoundFinding Reason = "NO_FOUND_FINDING"
	// ReasonAbsenceIsNotASettlement: an absence finding exists. An absence never settles a slot; a release needs a new decision and a new grant, and is not built here.
	ReasonAbsenceIsNotASettlement Reason = "ABSENCE_IS_NOT_A_SETTLEMENT"
	// ReasonContradictoryEvidence: the slot has both a confirmation and an absence finding. Nothing moves until a person reads it.
	ReasonContradictoryEvidence Reason = "CONTRADICTORY_EVIDENCE"
	// ReasonSlotNotDispatched: the slot is RESERVED: it was never sent, so no outcome can settle it.
	ReasonSlotNotDispatched Reason = "SLOT_NOT_DISPATCHED"
	// ReasonSlotSettled: the slot has already left DISPATCHED (APPLIED, RELEASED, or UNKNOWN on an unknown verdict) or its event is already on the Record.
	ReasonSlotSettled Reason = "SLOT_SETTLED"
	// ReasonNeedsOutcomeSettle: the slot is UNKNOWN and Outcome's finding reads the effect FOUND. An UNKNOWN slot is never moved by its holder (A985): only the Outcome login's own settle function moves it (migration 0059),
	// and Execution has no way to call it.
	ReasonNeedsOutcomeSettle Reason = "NEEDS_OUTCOME_SETTLE"
	// ReasonMovedByAnother: the slot was not DISPATCHED when the move was about to be made (another settler won); nothing is written.
	ReasonMovedByAnother Reason = "MOVED_BY_ANOTHER"
)

// Move is a slot moved and its event, written in one transaction.
type Move struct {
	SlotKey   string
	SlotEpoch int64
	GrantID   string
	To        To
	EventID   string
	// FindingID is the Outcome finding the move rests on; empty for UNKNOWN, which rests on none.
	FindingID string
}

// Skip is a slot of the correlation that was left alone, and why.
type Skip struct {
	SlotKey   string
	SlotEpoch int64
	Reason    Reason
}

// Result is what one Settle did. Both lists are empty when the Record says nothing that moves a slot.
type Result struct {
	Moves []Move
	Skips []Skip
}

// Errors. A skip is never an error; an error means the Record or the database could not be read or written, and nothing of the failed slot was kept.
var (
	// ErrConfig is returned when the Settler is not fully wired. Nothing is read or written.
	ErrConfig = errors.New(errPrefix + "the settler is not fully wired")
	// ErrRequest is returned for a request that is not well formed or a context with no deadline.
	ErrRequest = errors.New(errPrefix + "the request is not well formed")
	// ErrRecord is returned when the tenant's Record cannot be read, does not verify, or holds an event of the correlation that does not decode as its contract defines it.
	ErrRecord = errors.New(errPrefix + "the Record cannot be believed")
	// ErrPayload is returned when a value of the slot does not fit the payload of its event; nothing is written.
	ErrPayload = errors.New(errPrefix + "the slot does not fit the payload of its event")
)

// Settler settles one tenant's slots. Pool is the tenant's execution login (the only login that may call effect_slot_advance and append core-execution events; the database takes the tenant from
// it, INV-12); Reader is the same tenant's record_read login, the one path into the Record. TenantID names the chain that is verified from genesis: a Settler whose Reader reads another tenant's
// chain fails that verification and does nothing.
type Settler struct {
	TenantID string
	Pool     *pgxpool.Pool
	Reader   chain.Queryer
	Rec      *chain.Appender
	// RollbackTimeout bounds the rollback after a failed write. It must be positive: the deployment owner sets it (REQ-AGT-005), and a settler without one refuses to write.
	RollbackTimeout time.Duration
}
