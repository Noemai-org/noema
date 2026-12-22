package effectfinding

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

const errPrefix = "effectfinding: "

// SchemaVersion is the record-event.v4 minor of a VERIFICATION_READ event that records one find_effect answer (A1047, A888, A945). Minor 4.5 adds the finding's predicate result (A1192).
const SchemaVersion = "4.5"

// EventType is the Record event type of a finding.
const EventType = "VERIFICATION_READ"

// Query is one find_effect request (action-connector.v1 FindEffectRequest): whether the effect of one idempotency key exists. It carries no credential: the reader that answers it holds the read credential.
type Query struct {
	TenantID       string
	SubjectRef     string
	IdempotencyKey string
}

// Effect is the effect a connector found: the command that made it, the system's own reference and when.
type Effect struct {
	Command   string
	EffectRef string
	AppliedAt time.Time
}

// Answer is a connector's find_effect answer. AsOf is the instant the connector says the answer holds for; the contract gives one only with ABSENT_AUTHORITATIVE, and a zero AsOf on the other answers is
// read as the instant of the read. Effect is set with FOUND.
type Answer struct {
	Kind   effectverify.Kind
	AsOf   time.Time
	Effect *Effect
}

// EffectReader is Outcome's read-only view of a connector's find_effect. It has no write method: an adapter that implements it holds the read credential and never the write credential (INV-38). A failed read
// returns a *verifier.ReadError (unavailable, malformed or refused); any other error is read as unavailable.
type EffectReader interface {
	FindEffect(ctx context.Context, q Query) (Answer, error)
}

// Clock is the injected clock.
type Clock interface{ Now() time.Time }

// Request is one read of a write whose outcome is not known. Every number in it comes from the pack or the connector's qualification record and none has a default here (AGENT-16): a missing settle window
// or in-flight horizon is a fault, never a value.
type Request struct {
	TenantID      string
	CorrelationID string
	// ReadID names this read across redeliveries (the id of the outbox event or of the watch check that asked for it): a redelivery of the same read finds its finding and writes nothing. It is the
	// Record event's object_ref and the slot finding's id, so it is an id of the form `evr_<ULID>`.
	ReadID string
	// Capability and TargetRef name the write as its DISPATCH_ATTEMPTED event does; a finding is about that write only.
	Capability string
	TargetRef  string
	// SubjectRef and IdempotencyKey are the find_effect request (the grant's opaque subject and the key the write was made under).
	SubjectRef     string
	IdempotencyKey string
	// ExpectedCommand is the command the write carried. A FOUND effect of another command is FOUND but does not match; empty means the match cannot be evaluated.
	ExpectedCommand string
	// SlotKey and SlotEpoch name the write's effect slot (A890: every governed write has one).
	SlotKey   string
	SlotEpoch int64
	// SlotWasUnknown says that the caller read the write's slot as UNKNOWN (A1167). Only then does an EFFECT_CONFIRMED finding ask for the settle of the slot to APPLIED (A985, migration 0059), in the
	// same transaction; a claim the database refuses (the slot is not UNKNOWN) rolls the whole finding back. An EFFECT_ABSENT_CONFIRMED finding never settles, whatever this says.
	SlotWasUnknown bool
	// DispatchedAt is the instant of the dispatch the finding is about.
	DispatchedAt time.Time
	// SettleWindowSeconds is the pack's settle window and InFlightHorizonSeconds the connector's absence_conditions.in_flight_horizon_seconds (its qualification record). nil is missing, and missing is a fault.
	SettleWindowSeconds    *int64
	InFlightHorizonSeconds *int64
	// WatchDeadline is the end of the watch a NOT_YET_KNOWN answer waits in (INV-28). MaxAge is the pack's freshness limit; zero declares none.
	WatchDeadline time.Time
	MaxAge        time.Duration
	// RemedyWatch asks that the post-remedy watch of this write be opened if, and only if, this read makes the write's verdict ACHIEVED with a FOUND finding of its own effect (A1147: the remedy reaches
	// ACHIEVED late). The writer hands it to its Store with that finding and with no other, and opens nothing itself. Its slot must be this request's. nil asks for none.
	RemedyWatch *verifier.RemedyWatch
}

// Result is what a read decided. Answer is the finding written on the Record, empty when the read gave no usable answer and nothing was written. A replayed read returns the finding the first delivery wrote
// and no verdict: the contract's payload does not hold the verdict's inputs (the matched command), so the verdict is the first delivery's.
type Result struct {
	Verdict       verifier.Verdict
	Reason        verifier.Reason
	Answer        effectverify.Kind
	AbsenceProven bool
	EventID       string
	Replayed      bool
}

// SlotState is the effect state a slot finding reads (migration 0059).
type SlotState string

// The two effect states a slot reads.
const (
	SlotEffectConfirmed       SlotState = "EFFECT_CONFIRMED"
	SlotEffectAbsentConfirmed SlotState = "EFFECT_ABSENT_CONFIRMED"
)

// Finding is the payload of the VERIFICATION_READ event: record-event.v4 EffectFindingPayload, member for member.
type Finding struct {
	Answer                 effectverify.Kind
	Capability             string
	TargetRef              string
	AsOf                   time.Time
	InFlightHorizonSeconds int64
	// PredicateResult is the verdict the read decided (the Verdict enum Outcome writes), stored with the finding so that a replay of the same read returns it from the Record (A1192, A1193(d)).
	PredicateResult string
}

// SlotFinding is the finding of the write's effect slot, written with the event in one transaction. AsOf is the finding's instant.
type SlotFinding struct {
	Key   string
	Epoch int64
	State SlotState
	AsOf  time.Time
}

// Write is everything one read stores in one transaction: the event first, then the slot finding. Slot is nil for an answer that no slot state reads (NOT_YET_KNOWN).
type Write struct {
	TenantID      string
	CorrelationID string
	ReadID        string
	Finding       Finding
	Slot          *SlotFinding
	// Watch is set only for a FOUND finding whose verdict is ACHIEVED and whose request asked for it: the Store opens the watch in the same transaction as the finding and rolls the finding back with
	// it if the watch cannot open (A1147, EC-E16).
	Watch *verifier.RemedyWatch
	// Settle asks the Store to call effect_slot_settle in the transaction that stores the finding (A1167): set only for an EFFECT_CONFIRMED slot finding of a slot the caller read as UNKNOWN.
	Settle bool
}

// Recorded is a finding as the Record holds it.
type Recorded struct {
	EventID string
	Answer  effectverify.Kind
	// PredicateResult is the verdict the finding stored, or "" for a finding written before minor 4.5, which holds none (A1192).
	PredicateResult string
}

// ErrRequest is returned, with nothing read and nothing written, for a request that is not well formed or a context with no deadline.
var ErrRequest = errors.New(errPrefix + "the request is not well formed")

// ErrNoStoredVerdict is returned for a replay of a read whose finding holds no predicate result (a finding written before record-event.v4 minor 4.5): no verdict is returned, since nothing on the Record
// supports one (INV-04, A1192).
var ErrNoStoredVerdict = errors.New(errPrefix + "the stored finding holds no verdict")

// ErrAlreadyRecorded is returned by Store.Record when another delivery of the same read stored its finding between the lookup and the insert.
var ErrAlreadyRecorded = errors.New(errPrefix + "the read already has its finding")

// Store keeps a finding. Find returns the finding already stored for a read. Record appends the event and records the slot finding in one transaction: the append comes first, and if it fails nothing else
// happens.
type Store interface {
	Find(ctx context.Context, tenantID, correlationID, readID string) (Recorded, bool, error)
	Record(ctx context.Context, w Write) (Recorded, error)
}

// The patterns of common.v1 that the generated types do not check: they check a closed object and its required members, not the strings in them. They are copied from the contract and a test holds
// them equal to it (Patterns).
const (
	packIDPattern      = `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`
	resourceRefPattern = `^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`
	timestampPattern   = `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`
)

var (
	packIDRe      = regexp.MustCompile(packIDPattern)
	resourceRefRe = regexp.MustCompile(resourceRefPattern)
	timestampRe   = regexp.MustCompile(timestampPattern)
)

// Patterns are the patterns of common.v1 the writer checks itself, by their name in the contract.
func Patterns() map[string]string {
	return map[string]string{"PackId": packIDPattern, "ResourceRef": resourceRefPattern, "Timestamp": timestampPattern}
}

// Payload is the finding as record-event.v4 defines its payload (EffectFindingPayload), after the checks the generated type does not make: a known answer, a capability that is a pack id, a target that is a
// resource reference, an instant with its zone (UTC) and a horizon of at least 0. A finding that fails any of them is an error and never a payload.
func (f Finding) Payload() (contracts.RecordEventV4EffectFindingPayload, error) {
	var answer contracts.RecordEventV4EffectFindingPayloadFindingAnswer
	switch f.Answer {
	case effectverify.Found:
		answer = contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND
	case effectverify.AbsentAuthoritative:
		answer = contracts.RecordEventV4EffectFindingPayloadFindingAnswerABSENTAUTHORITATIVE
	case effectverify.NotYetKnown:
		answer = contracts.RecordEventV4EffectFindingPayloadFindingAnswerNOTYETKNOWN
	default:
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe answer %q is not one of the three of find_effect", errPrefix, f.Answer)
	}
	if f.AsOf.IsZero() {
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe finding has no instant", errPrefix)
	}
	asOf := f.AsOf.UTC().Format(verifier.TimestampLayout)
	switch {
	case !packIDRe.MatchString(f.Capability):
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe capability %q is not a pack id", errPrefix, f.Capability)
	case !resourceRefRe.MatchString(f.TargetRef):
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe target %q is not a resource reference", errPrefix, f.TargetRef)
	case !timestampRe.MatchString(asOf):
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe instant %q is not a timestamp", errPrefix, asOf)
	case f.InFlightHorizonSeconds < 0:
		return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe in-flight horizon is negative", errPrefix)
	}
	p := contracts.RecordEventV4EffectFindingPayload{FindingAnswer: answer, Capability: contracts.CommonV1PackId(f.Capability), TargetRef: contracts.CommonV1ResourceRef(f.TargetRef),
		AsOf: contracts.CommonV1Timestamp(asOf), InFlightHorizonSeconds: f.InFlightHorizonSeconds}
	if f.PredicateResult != "" {
		v := contracts.EnumsV3Verdict(f.PredicateResult)
		if err := v.UnmarshalJSON([]byte(strconv.Quote(f.PredicateResult))); err != nil {
			return contracts.RecordEventV4EffectFindingPayload{}, fmt.Errorf("%sthe predicate result %q is not a verdict: %w", errPrefix, f.PredicateResult, err)
		}
		p.PredicateResult = &v
	}
	return p, nil
}
