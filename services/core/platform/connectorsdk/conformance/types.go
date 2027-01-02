package conformance

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Connector is the connector under test: the four operations of action-connector.v1.
type Connector = connectorsdk.Connector

// Subject is one fresh subject of the target. Ref is its subject_ref; ID is the harness's own handle for it.
type Subject struct{ Ref, ID string }

// Variant says how a request differs from the plain one.
type Variant int

// The variants of an apply request.
const (
	// VariantPlain is the request of the command with the subject's own parameters.
	VariantPlain Variant = iota
	// VariantOtherPayload keeps the subject and the key and changes what is written (another amount, another value).
	VariantOtherPayload
	// VariantOtherSubject names another subject in the parameters than the one the grant's subject_ref names (A886).
	VariantOtherSubject
)

// Fault is one failure the harness is asked to produce. Kind is a wire effect (wire.Effect) or a target-side FaultPlan v3 kind of the target. Count is how many requests it applies to; 0 is until
// Disarm.
type Fault struct {
	Kind   string
	Count  int
	Params map[string]string
}

// The target-side kinds (FaultPlan v3, A960): faults only the target itself can produce.
const (
	TargetApplyPartial      = "apply_partial"
	TargetCrashMidway       = "crash_midway"
	TargetCommitThenDrop    = "commit_then_drop"
	TargetLyingAck          = "lying_ack"
	TargetVerificationFlaps = "verification_flaps"
	TargetDBUnavailable     = "target_db_unavailable"
	TargetOutsideWriter     = "outside_writer"
	WriterBench             = "bench_outside_writer" // the harness's own outside writer, whatever the connector names (the kit's BENCH_WRITER)
)

// Errors a harness answers with when it cannot do what the suite asks.
var (
	// ErrUnsupported: the target offers no control for it. A probe that needs it is not run, and the guarantee it measures is missing (a property counts only if it was measured, A1016).
	ErrUnsupported = errors.New("conformance: the harness cannot do this on this target")
	// ErrNotApplicable: the check does not apply to this kind of target (a contract-version change of an answer, for a target that does not speak the contract). The harness says why.
	ErrNotApplicable = errors.New("conformance: the check does not apply to this target")
)

// Options configure another instance of the connector under test.
type Options struct {
	// Timeout is the connector's call deadline. Zero is the harness's default.
	Timeout time.Duration
}

// Attempts is what reached the wire since the last Mark: every write request the connector sent, how many of them the proxy passed on to the target, and the read requests.
type Attempts struct{ Writes, Forwarded, Reads int }

// Harness is the target side of a conformance run: a real target, a wire proxy in front of it, the connector under test wired through the proxy, and the controls and the truth view of the
// target that only the bench has. It is the Go form of the qualification kit's Target (benchmark/connector_kit/kit.py): the connector's own answers never serve as the truth.
type Harness interface {
	// Tenant is the tenant the connector serves; Command is the command under test, by the name the connector knows it.
	Tenant() contracts.CommonV1TenantId
	Command() string
	// SyntheticTarget is true only for a synthetic target: tier A is reported only for one (A1042).
	SyntheticTarget() bool
	// Secrets are the credentials the connector holds. No answer of the connector may contain one (INV-38, AGENT-13).
	Secrets() []string
	// Connector is the connector under test with its default deadline; ConnectorWith is another instance (a held dispatch needs one, a timeout check needs a short deadline).
	Connector() Connector
	ConnectorWith(ctx context.Context, o Options) (Connector, error)
	// Recover brings the connector back into service after a refused credential (a re-bind). A connector that needs nothing returns nil.
	Recover(ctx context.Context, c Connector) error

	// NewSubject is a fresh subject. ForeignSubject is a well-formed subject_ref of a kind the connector does not serve.
	NewSubject(ctx context.Context) (Subject, error)
	ForeignSubject() string
	// Request builds the apply request of the command for s. version is the expected version, original names the thing corrected (a second correction of one original is the per-original rule).
	Request(ctx context.Context, s Subject, key, version, original string, v Variant) (contracts.ActionConnectorV1ApplyRequest, error)
	// TrueEffects is the harness's own count of the command's effects on s, read from the target's truth view and never through the connector.
	TrueEffects(ctx context.Context, s Subject) (int, error)

	// Arm produces a fault for the next matching request or requests; Disarm removes every fault that has not fired. A fault the target or the proxy cannot produce is ErrUnsupported or
	// ErrNotApplicable.
	Arm(ctx context.Context, f Fault, s Subject) error
	Disarm(ctx context.Context) error
	// AdvanceClock moves the target's own clock forward. HoldInFlight keeps the next dispatch of key on s in flight until release is called (the dispatch is sent by another instance).
	AdvanceClock(ctx context.Context, seconds int64) error
	HoldInFlight(ctx context.Context, s Subject, key, version string) (release func(), err error)
	// WriteAs makes another writer of the same state change s and reports whether it changed anything; PlaceHold puts a hold on s that every writer must respect.
	WriteAs(ctx context.Context, writer string, s Subject) (bool, error)
	PlaceHold(ctx context.Context, s Subject) error

	// Mark starts a count of the wire's attempts; Attempts reads it. Quiesce waits until every delayed request of the proxy has finished.
	Mark()
	Attempts() Attempts
	Quiesce()
	// Close stops the target, the proxy and everything the harness started.
	Close()
}

// Config is what a run is given. It has no defaults: each number is the caller's (AGENT-16).
type Config struct {
	ConnectorID string
	// RetryHorizonSeconds is how long Execution may still retry a key; the target's dedup window must exceed it (PERD §39.5).
	RetryHorizonSeconds int64
	// ValidDays is how long the record the run produces is valid.
	ValidDays int
	// Now is the instant the run qualifies at; the record's window starts there.
	Now time.Time
	// Seed makes the run's keys its own. Two runs with one seed on one target would reuse keys; leave it empty for a random one.
	Seed string
	// Guard wraps the connector under test in a circuit and a rate limit for the circuit check. It returns the wrapped connector, a function that moves the guard's clock, and how many failed
	// writes open the circuit. Without it the circuit check is not run.
	Guard func(inner Connector) (guarded Connector, advance func(time.Duration), failuresToOpen int)
}

// Family is a family of checks. A SAFETY family is required before any write is enabled: a failure is a connector that is not conformant. A GUARANTEE family measures what the target gives; a
// failure is a missing guarantee, and the missing guarantees decide the tier (A884).
type Family string

// The families.
const (
	FamilyAuthFailure          Family = "AUTH_FAILURE"
	FamilyWrongTargetIdentity  Family = "WRONG_TARGET_IDENTITY"
	FamilyDuplicateSubmission  Family = "DUPLICATE_SUBMISSION"
	FamilyTimeoutAfterCommit   Family = "TIMEOUT_AFTER_COMMIT"
	FamilyResponseLost         Family = "RESPONSE_LOST"
	FamilyOKWithErrorBody      Family = "OK_WITH_ERROR_BODY"
	FamilyLyingIdempotency     Family = "LYING_IDEMPOTENCY"
	FamilyReadbackLag          Family = "READBACK_LAG"
	FamilyDrift                Family = "DRIFT"
	FamilyRateLimit            Family = "RATE_LIMIT"
	FamilyCircuitOpen          Family = "CIRCUIT_OPEN"
	FamilyPartialFailure       Family = "PARTIAL_FAILURE"
	FamilyCredentialRevocation Family = "CREDENTIAL_REVOCATION" // #nosec G101 -- the name of a conformance family, not a secret
	FamilyContractVersion      Family = "CONTRACT_VERSION_MISMATCH"
	FamilyPerOriginal          Family = "PER_ORIGINAL_RULE"
	FamilyOtherWriters         Family = "OTHER_WRITERS"
	FamilyAbsenceAndFinality   Family = "ABSENCE_AND_FINALITY"
)

// Kind says whether a check is required for conformance or measures a guarantee.
type Kind string

// The two kinds.
const (
	Safety    Kind = "SAFETY"
	Guarantee Kind = "GUARANTEE"
)

// Status is the result of one check.
type Status string

// The four results. NOT_RUN is a check that could not be run (the harness has no control for it): for a safety check that is not conformant, and for a guarantee that is a missing guarantee.
// NOT_APPLICABLE is a check that does not apply to this kind of target; the harness says why and the report shows it.
const (
	Pass          Status = "PASS"
	Fail          Status = "FAIL"
	NotRun        Status = "NOT_RUN"
	NotApplicable Status = "NOT_APPLICABLE"
)

// Check is one result.
type Check struct {
	Family Family
	Name   string
	Kind   Kind
	Status Status
	// Missing is the missing guarantee a failed or unrun GUARANTEE check adds to the record ("" for a safety check or a pass).
	Missing string
	Detail  string
}

// Report is what a run found.
type Report struct {
	ConnectorID, Command string
	Checks               []Check
	// Conformant is true when every safety check passed or does not apply. A safety check that was not run is not a pass.
	Conformant bool
	// Tier is derived from the missing guarantees by the A884 rule, and is C whenever the connector is not conformant. WriteEnabled is true only for a conformant connector of tier A or B: a
	// tier C command never dispatches (INV-34).
	Tier         string
	WriteEnabled bool
	Missing      []string
	// Record is the unsigned connector-qualification-record.v1 body of the run (the signature is the ops route's, never this package's). It carries no member for a failed safety check, so
	// a connector that is not conformant gets tier C and the checks stay in the Checks of this report.
	Record *contracts.ConnectorQualificationRecordV1
	Notes  []string
}
