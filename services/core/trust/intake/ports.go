package intake

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// ErrNotFound is returned by Intents.Get for an intent that does not exist or that the tenant does not own. The two are the same answer (REQ-TRU-003).
var ErrNotFound = errors.New("intake: not found")

// ErrInvalid is returned by Intents.Verify for an admitted intent that no longer passes the gate's own checks (schema, status, signature, hash).
var ErrInvalid = errors.New("intake: invalid")

// Session is what Trust takes from the authenticated session (INV-12): never from the request body, never from the model.
type Session struct {
	TenantID    string
	PrincipalID string
	Role        string // the role of the session (ruling A205, Q5); empty is refused at T6
}

// Request is one thing to decide: a typed request, not a conversation (REQ-TRU-011).
type Request struct {
	Session       Session
	CorrelationID string
	IntentRef     string // `int_<id>@<version>`: the admitted intent and the version the caller means
	// EvidenceSnapshotID and EvidenceUnavailable are the orchestrator's EvidenceRef: the sealed snapshot the Evidence Layer built for the intent, and whether a source could not
	// be read. T9 decides what they mean (and records the evidence read from the snapshot); T10 to T12 work from the same snapshot; nothing before T9 looks at them.
	EvidenceSnapshotID  string
	EvidenceUnavailable bool
	// TurnID is the client's request ID of the turn this request answers (a lower-case UUID, canonical-input request_id), a typed value and no text (A581, A590; interim, relayed). The
	// intake uses it only as the key of an early decision: an ESCALATE reached before the evidence and the policy were evaluated is recorded under it. Empty is allowed; such an ESCALATE
	// is then not recorded and the evaluation ends in UNKNOWN INTERNAL_ERROR (A578), as before.
	TurnID string
}

// AdmittedIntent is what Trust needs of a stored, admitted Intent Object. The adapter reads it from the intent store and builds it; Trust does not parse the model's text.
type AdmittedIntent struct {
	TenantID      string
	IntentID      string
	Version       int
	IntentNode    string
	IntentHash    string
	CorrelationID string
	PrincipalID   string // the principal the document names: the session's, written by the gate (INV-12)
	// TargetRef is the target the stored intent names, resolved by the adapter from the intent store (never from the request): the target T8 checks the principal owns and the
	// only target a plan step may act on. Empty for an intent that names none.
	TargetRef string
	// NamedRef is the resource the person named by its written reference (AMB-01): the words of the node's searched slot when they are a whole reference in the pack's format, which only the core
	// writes there. It says what was named, not that it exists or is theirs. Empty for an intent that names none.
	NamedRef string
	// RequestedCapability is the capability the stored intent asks for (A370): the value of the node's capability Reference slot, read by the adapter from the stored document and the pack,
	// never from the request. Empty for an intent that asks for none. T4 and the authorized set read it; Verify holds it to the stored one.
	RequestedCapability string
	// Slots are the RESOLVED slot values of the stored intent, by slot name (A543, interim, relayed): the value in its canonical text form (a Reference's value, a Resource's reference). A
	// slot that is absent, unresolved or ambiguous has no entry, which a pack predicate reads as null. The adapter reads them from the stored document, never from the request (AGENT-09),
	// and the intake passes the intent to the Writes port as it read it, so the node's `write_when` is evaluated over exactly these values.
	Slots map[string]string
	// SlotOrder is the required slots of the intent in the pack's declaration order, as the stored document lists them (A803 item 4). The adapter reads it from the stored document; the intake
	// asks about the first of them that is not resolved. Empty for an adapter that does not give it.
	SlotOrder []string
	// LogicalResolutionEpoch is the epoch stored with the intent (A345 S1, A520), read by the adapter from the intent store's column and never from the request or a step (A1303). Zero means the adapter
	// gave none; a stored epoch is at least one.
	LogicalResolutionEpoch int
	View                   decide.IntentView
	// Agent is set for an intent a third-party agent proposed (Mode 2; A1490 D5, BEN-39 P5b): the delegation the agent acted under, read by the adapter from the stored, hashed document and
	// never from the request (AGENT-09). Every grant of the intent's ALLOW is issued as the agent's, so Execution's last check before the commit reads it (A1490 D13, S4). nil for every other intent.
	Agent *AgentActor
}

// AgentActor is the agent an admitted intent was proposed by, as Trust carries it into the grant: the delegation reference (dlg_...), which the grant signs.
type AgentActor struct {
	DelegationRef string
}

// Intents reads admitted intents. Get returns ErrNotFound for an unknown intent and for another tenant's, the same answer for both.
type Intents interface {
	Get(ctx context.Context, tenantID, intentID string, version int) (AdmittedIntent, error)
	// LatestVersion is the newest version of the intent; a request for an older one is refused (T1: latest version).
	LatestVersion(ctx context.Context, tenantID, intentID string) (int, error)
	// Verify repeats the gate's own checks on the stored intent (schema, status, signature, hash) and returns ErrInvalid when one fails.
	Verify(ctx context.Context, a AdmittedIntent) error
}

// Writes answers the two questions of T3: does this intent lead to a write, and are writes enabled for the tenant (the kill switch, and the pack loaded).
type Writes interface {
	NeedsWrite(ctx context.Context, a AdmittedIntent) (bool, error)
	Enabled(ctx context.Context, tenantID string) (bool, error)
}

// Capability is a capability the intent names.
type Capability struct {
	ID         string
	Registered bool
	Prohibited bool
	// RoleAllowed is the registry's answer for the role of the session (A255): whether a session with that role may use this capability (the capability descriptor's roles).
	// Check fills it; Requested does not need it (T6 already checked the role for the intent node).
	RoleAllowed bool
}

// Capabilities answers T4: the capability the intent asks for, if it asks for one (the `requested_remedy` slot), with whether the registry knows it and whether it is
// prohibited. present is false when the intent names none.
type Capabilities interface {
	Requested(ctx context.Context, a AdmittedIntent) (c Capability, present bool, err error)
	// Check is the registry's answer for one capability ID, the tenant and the role of the session (the tenant is the session's, A1174: a router answers from the pack of that tenant): the capabilities of a plan's steps are checked here at T14, one by one, not only the
	// one the intent names, and each for the role (A255, the safer reading: the role of the session is never assumed to be allowed).
	Check(ctx context.Context, tenantID, capabilityID, role string) (Capability, error)
	// Authorized is the set of capability IDs the intent and the tenant's policy authorize for this intent node, as pack data (the capabilities of the pack's action graph the
	// intent's capability roots, reads included; a pack names them, the core holds no capability ID, INV-14). The intake adds the intent's own capability and reads the set once per
	// evaluation, at T11 for a write. For a write it is what the evaluation checks, each capability of it: T11 asks the tenant's policy about every one (A306: a capability the
	// policy denies for the session's role ends the evaluation, whichever step of the graph uses it), T12 asks the dispatch budget of every one (Codex P2 on noema#572; the Dispatches
	// adapter must answer Limit >= 1 for a read capability, a Limit of 0 is UNKNOWN), and T14 refuses (PLAN_INVALID) a plan step outside it (Codex P1) or one the registry and the
	// role do not allow. For a read (T3: no write) T11 asks the policy about the intent's own capability only, as before. An error is never "none": the evaluation ends in UNKNOWN.
	Authorized(ctx context.Context, a AdmittedIntent) ([]string, error)
}

// Scope answers T5: is the intent node in scope for the tenant.
type Scope interface {
	InScope(ctx context.Context, tenantID, intentNode string) (bool, error)
}

// Authority answers T6: may a session of this tenant with this role act on this intent node (the trust profile's `roles_allowed`; the tenant is the session's, A1174).
type Authority interface {
	RoleAllowed(ctx context.Context, tenantID, intentNode, role string) (bool, error)
}

// Ports are the adapters the intake needs: ports.go for T1 to T6, ports_t7_t9.go (Candidates, Ownership and Evidence, the only ports that read about a target, held only by
// T7, T8 and T9), ports_t10_t12.go and ports_t13_t15.go (Confirmations, Planner and Recorder). A nil port makes Evaluate refuse to run.
type Ports struct {
	Intents       Intents
	Writes        Writes
	Capabilities  Capabilities
	Scope         Scope
	Authority     Authority
	Candidates    Candidates
	Ownership     Ownership
	Evidence      Evidence
	Reconciler    Reconciler
	Policies      Policies
	Clocks        Clocks
	Confirmations Confirmations
	Planner       Planner
	Recorder      Recorder
	Dispatches    Dispatches
}
