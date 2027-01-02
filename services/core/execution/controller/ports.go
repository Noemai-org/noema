package controller

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// Everything below is a port: the controller owns the order of the protocol and the rules about what may
// happen between steps, and nothing else. Production implementations (Postgres, the Tushe and case adapters,
// the registry and evidence reads) are separate tasks; the simulation and the integration test supply the rest.

// GrantSource loads a stored grant. A grant that does not exist is an error, not a void.
type GrantSource interface {
	Load(ctx context.Context, tenantID, grantID string) (SignedGrant, error)
}

// KeyVerifier is what Execution holds of Trust's signing identity at E1: a verifier that can authorise and nothing else, over Trust's public keys (SEC-20; SoT §47.4, F-5). It pins the
// algorithm and the identity per key ID, applies the domain label of the grant's own major, binds the signed body to the tenant the caller names, and refuses a retired, revoked or
// unregistered key. It has no signing function and no path to a private key; the type does not offer one, so Execution cannot be handed a Signer by mistake.
type KeyVerifier = sigverify.Authoriser

// ReceiptSigner signs an Execution Receipt document (without sig) with Ed25519 under the newest ACTIVE key of core-execution and returns the key
// ID, the 128-hex signature and the exact bytes signed, which the Ledger stores (DEC-2026-11-01 D6, D8). The private key is never in PostgreSQL.
// execution/signing.Ring satisfies it through SignReceipt. Grants are Ed25519, signed by Trust alone and verified here through KeyVerifier with its public keys.
type ReceiptSigner interface {
	SignReceipt(ctx context.Context, doc map[string]any) (keyID, sigHex string, signedJCS []byte, err error)
}

// Binder reads the authoritative state that E3 to E6 compare with. It has no side effects.
type Binder interface {
	// LatestIntentHash is the hash of the latest admitted intent of the grant's investigation (E3).
	LatestIntentHash(ctx context.Context, g Grant) (string, error)
	// DecisionStillAllowed reports that the grant's decision outcome is ALLOW and its policy version is still ACTIVE (E4).
	DecisionStillAllowed(ctx context.Context, g Grant) (bool, error)
	// ActivePolicyVersion returns policy_id@version of the grant's policy as it is ACTIVE now, or "" when that policy has no active
	// version. Only the grant's own policy_id is looked up: versions are never compared across policy IDs (ruling of 5 Nov 2026).
	ActivePolicyVersion(ctx context.Context, g Grant) (string, error)
	// Plan returns the stored plan step the grant names, with the parameters to send (E5).
	Plan(ctx context.Context, g Grant) (PlanStep, error)
	// WritesEnabled is false when the tenant kill switch is on or the circuit is open (E6). An error means
	// "could not read", which the controller treats as disabled (REQ-EXE-008, fail closed).
	WritesEnabled(ctx context.Context, tenantID string) (bool, error)
}

// PlanStep is what E5 compares with the grant and what E9 sends.
type PlanStep struct {
	PlanHash      string
	Step          int64
	CapabilityID  string
	Registered    bool
	Prohibited    bool
	AdapterExists bool
	Params        map[string]any
	KeyFields     KeyFields
	TimeoutMS     int64 // from the capability descriptor
	Conditional   bool  // CONDITIONAL_WRITE: send the grant's target versions as expected versions
	// GovernedWrite is true when the capability's descriptor (capability-descriptor.v3) declares `governed_write` (A943). Its grant must then carry a slot key and a slot epoch.
	GovernedWrite bool
	// ConnectorRef and ConnectorCommand are the descriptor v3 `adapter_binding.connector_ref` and `.command` of the capability: the connector and command whose current qualification places the write at a
	// tier (REQ-EXE-010). MinConnectorTier is `governed_write.min_connector_tier` (A, B or C): the lowest tier
	// at which the write may be dispatched. All three are required of every write (EXE-16, A2312): a step with any of them empty or unknown is refused at bind, never read as a default (INV-03, AGENT-16).
	ConnectorRef     string
	ConnectorCommand string
	MinConnectorTier string
	// RevalidationReads are the descriptor's `revalidation_reads` names in the order the pack declares them (A1207 (5)). A failed revalidation names the first changed fact in this order.
	RevalidationReads []string
	// Correction is true when the descriptor's `governed_write.archetype` is COMPENSATING: the write corrects an effect (A1662). It is recorded, never decided on here.
	Correction bool
}

// Qualifier reads the current, signature-verified qualification of one connector command for one tenant (REQ-EXE-010, REQ-OPS-006; A953, A1024). It returns nil with no error when there is none,
// or when the newest record does not verify, and an error when the read cannot be made. The tier comes from here and from nowhere else: never from a request, a grant or a parameter (INV-34).
type Qualifier interface {
	Qualification(ctx context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error)
}

// KeyFields are the PERD 27.2 inputs that the plan and grant supply; the attempt is never one of them.
type KeyFields struct {
	SubjectRef, LogicalAction, ReasonCode, PolicyScope, LogicalResolutionEpoch string
}

// Revalidation is the result of E7.
type Revalidation struct {
	Passed       bool
	ChangedFacts []string // the facts that differ from the evidence set, ownership or freeze
}

// Revalidator re-reads exactly the descriptor's revalidation reads, fresh, and compares them (E7).
// An error means a read could not be made.
type Revalidator interface {
	Revalidate(ctx context.Context, g Grant, step PlanStep) (Revalidation, error)
}

// SpendCommand is everything E8 commits in one transaction.
type SpendCommand struct {
	Grant          Grant
	IdempotencyKey string
	LogicalAction  string
	// GovernedWrite: reserve the grant's effect slot in this same transaction (A943, A888); the idempotency key is the slot holder's logical key (A1005), and a grant that names a slot key reserves its slot whether or not this is set.
	GovernedWrite bool
	// Facts are what the tier gate read at E7 for a governed write (A1662): the spend records them on EFFECT_SLOT_DISPATCHED in the same transaction, before the dispatch. Nil for a step that is not a
	// governed write; such a spend that still reserves a slot records only the slot, the decision and whether it rests on an absence.
	Facts *DispatchFacts
	// Tier is what the tier gate asks of the step's connector (REQ-EXE-010), for the spend to ask again inside its transaction: a qualification that was lowered, withdrawn or replaced, or that
	// expired, since E7 stops the write. The zero value names no minimum, so it is refused, never read as "no check" (INV-03).
	Tier TierCheck
}

// DispatchFacts are the members of EFFECT_SLOT_DISPATCHED (record-event.v4 minor 4.6, A1662) that only the dispatch path knows: the tier gate's need at E7 (Mode, AUTONOMOUS or APPROVED), the
// tier of the qualification it read, whether that qualification was unexpired at the gate's clock reading, and whether the capability's descriptor declares the archetype COMPENSATING.
type DispatchFacts struct {
	Mode                 string
	QualifiedTier        string
	QualificationCurrent bool
	Correction           bool
}

// SpendResult is the answer of E8.
type SpendResult struct {
	Spent            bool
	Replay           bool   // the grant ID or its nonce was already spent
	Expired          bool   // the grant was past its expires_at, by the clock, inside the spend transaction (A2079): nothing was written; the Controller voids it as EXPIRED
	WritesDisabled   bool   // the kill switch was read inside the transaction and was on
	PolicySuperseded bool   // the grant's policy has a newer published version, read inside the transaction (D8, A297): nothing was written
	IntentSuperseded bool   // the investigation has a later intent than the grant's, read inside the transaction (INP-01, A404): nothing was written
	BudgetSpent      bool   // the database refused the dispatch event: the key's budget is used up (ruling A153); nothing was written
	Attempt          int64  // the attempt number of this dispatch for the key
	SlotAnswer       string // the slot of a governed write was not free (REMEDY_SLOT_TAKEN, VERIFY_BY_KEY, ALREADY_CORRECTED, or SLOT_EPOCH_STALE when the grant's epoch is not the one reserved, A1005): nothing was written (A888, INV-37)
	// AgentKeysInvalid: the grant's actor is an agent and the tenant's agent key list was INVALID (or held back, or not wired) at the last read before the commit (BEN-39 P4; OD-P-228 point 4;
	// S4). Nothing was written; the grant stays ISSUED and nothing is retried (Q7).
	AgentKeysInvalid bool
	// AgentCredentialRevoked: the list was VALID and the grant's delegation, or its one key, is absent, expired or out of scope (revocation is the absence of the entry). Nothing was written; the
	// Controller voids the grant, as a brake hit does.
	AgentCredentialRevoked bool
	// ModeVoid: the capability's setting, read inside the transaction, is no longer the one the grant is bound to (REQ-TRU-017; INV-17). It is the reason the Controller voids the grant for; nothing was
	// written. Empty when the setting stands.
	ModeVoid VoidReason
	// TierRefusal: the connector's qualification, read inside the transaction, no longer allows the write (REQ-EXE-010; INV-34). It is the gate's verdict, which the Controller voids the grant for; nothing
	// was written. Zero when the gate allows the write.
	TierRefusal connector.Verdict
}

// AgentKeys is the agent key list's check at the E8 spend (BEN-39 P4; A1509 as amended; S4; A1677). The spend calls it as the last read inside the spend transaction, for any grant that carries a
// delegation or the AGENT actor kind (A1677: a grant with no actor kind but a delegation is read too; a missing answer refuses, never reads as human): listValid is false while the tenant's list is
// INVALID; authorized is true only when the delegation is present, is the grant's principal's (principalID, A1831), unexpired at now, covers the capability and its key is present. It must have no side effects (SR B1): it reads the held state and
// never reloads, records or changes it; the reload is the Reloader's Settle, called before the transaction. A file read cannot join the serialisable snapshot: a key removed between this read and the
// commit is not seen by that one spend (the residual window of D13); the principal brake is the atomic layer.
type AgentKeys interface {
	DelegationStatus(ctx context.Context, tenant, delegationRef, principalID, capability string, now time.Time) (listValid, authorized bool)
}

// Event is a Record event (PERD section 32.2). The Record never acts.
type Event struct {
	Type    string
	Kind    string // SECURITY_EVENT only
	GrantID string
	Detail  string
	// PolicyVersion is the policy version the grant was issued under (S11): a policy change is told apart from other changes only by it.
	PolicyVersion string
	// Reason and CapabilityID are the members of a REVALIDATION_FAILED event (record-event.v4 minor 4.5, A1154, A1182): Reason is a code of errors.v4, CapabilityID the capability of the refused step. They
	// are the event's payload, with PolicyVersion, and never free text.
	Reason       string
	CapabilityID string
	// ChangedFact is the name of the fact kind that changed, written with the reason EVIDENCE_STALE (record-event.v4 minor 4.5, A1193(c), A1202): a name and never a value (AGENT-13).
	ChangedFact string
	// Payload, when set, is the event's payload; otherwise a Detail (and a PolicyVersion) becomes the payload.
	Payload map[string]any
}

// Refusal is what a void that refuses a write adds to GRANT_VOIDED (record-event.v4 minor 4.5, A1154): Reason is a code of errors.v4 and CapabilityID the capability of the refused step. A void that is not
// a refusal of a capability carries none.
type Refusal struct {
	Reason       string
	CapabilityID string
}

// Ledger is the one place that writes Postgres. Spend and Complete are single transactions; the Record
// events they carry are appended inside them, so a failed append fails the step and nothing is dispatched
// (PERD 32.4).
type Ledger interface {
	// Append writes Record events outside a spend, for example REVALIDATION_PASSED.
	Append(ctx context.Context, tenantID string, events ...Event) error
	// Spend is E8: insert grant_spend (unique grant ID and nonce), insert the idempotency record
	// (DISPATCHING), append GRANT_SPENT and DISPATCH_ATTEMPTED, all or nothing. It reads the kill switch
	// inside the same transaction.
	Spend(ctx context.Context, cmd SpendCommand) (SpendResult, error)
	// Void records GRANT_VOIDED and the RecoveryRequest addressed to Trust, once per grant. A refusal of a capability (a connector tier refusal at bind) adds its reason and capability to the event.
	Void(ctx context.Context, g Grant, reason VoidReason, refusal *Refusal) error
	// Complete is E11: insert the signed receipt (one per grant and attempt; the first writer wins), update
	// the idempotency record, append RECEIPT, and enqueue the Outcome verification. It returns false when a
	// receipt for this grant and attempt already exists.
	Complete(ctx context.Context, r Receipt) (written bool, err error)
	// Dispatching lists spent attempts with no receipt (the sweeper's input).
	Dispatching(ctx context.Context, tenantID string) ([]Pending, error)
}

// Pending is a spent attempt that has no receipt.
type Pending struct {
	GrantID        string
	TenantID       string
	CorrelationID  string
	IdempotencyKey string
	CapabilityID   string    // the grant's capability, a pack ID: what the swept receipt names (execution-receipt.v1 logical_action)
	SpentAt        time.Time // when the attempt was spent: the swept receipt's dispatched_at (S9)
	Attempt        int64
}

// DispatchRequest is the single write of E9.
type DispatchRequest struct {
	TenantID       string
	GrantID        string
	PrincipalID    string // from the grant, which took it from the authenticated session (INV-12)
	IdempotencyKey string
	Attempt        int64
	CapabilityID   string
	TargetRef      string
	Params         map[string]any
	ExpectedFrom   []TargetVersion // empty unless the step is conditional
	// SlotKey is the grant's effect slot of a governed write (A890, A943); empty on any other write.
	SlotKey   string
	TimeoutMS int64
}

// Dispatcher makes the write. It never retries: a second call is a second write attempt and needs a second
// grant (REQ-EXE-006). A timeout is reported as a class, never as an error that could be read as failure.
type Dispatcher interface {
	Dispatch(ctx context.Context, req DispatchRequest) TransportResult
}

// IDs makes receipt IDs. The real generator is ULID-based (PERD 32.3); the simulation is seeded. An error means the ID
// source (its entropy) is unavailable.
type IDs interface {
	ReceiptID() (string, error)
}

// ErrIDSource is returned when a receipt ID cannot be minted. The controller returns it before it spends the grant, so
// nothing is dispatched and the grant stays unspent.
var ErrIDSource = errors.New("the receipt ID source is unavailable")

// Clock is the platform clock interface.
type Clock interface {
	Now() time.Time
}

// StaleVersion is one stale-version void as the grant store tells it to an observer (EXE-13; A1530, A1590): whose it was, the capability and the verified principal of the grant, and the instant.
type StaleVersion struct {
	TenantID     string
	CapabilityID string
	Principal    string
	At           time.Time
}
