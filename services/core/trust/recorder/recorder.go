package recorder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	errPrefix    = "recorder: "
	schemaV      = "2.0"
	schemaVModes = "2.1" // decision-record.v2 minor 2.1 (A2285): the reason CAPABILITY_MODE_NOT_SET
	emitter      = "core-trust"
	timeLayout   = "2006-01-02T15:04:05.000Z"

	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgIntegrityViolation  = "23000"                                   // integrity_constraint_violation: the code the confirmation_request chain trigger raises (migration 0032)
	dispositionKey        = "decision_record_disposition_fkey"        // migration 0012: (tenant, disposition) must be an ESCALATE decision of the same tenant
	questionRoundKey      = "decision_record_clarification_round_key" // migration 0224: one question per round of a slot of a conversation
	confirmationEventKey  = "confirmation_spend_event_key"            // migration 0028: UNIQUE (tenant_id, confirmation_event_id)
	confirmationValid     = "confirmation_spend_confirmation_valid"   // migration 0028: the trigger that refuses a confirmation that is unknown, expired or given for another action
)

// Errors of Write. Callers compare with errors.Is.
var (
	// ErrRequest is returned for a request with a malformed or missing field.
	ErrRequest = errors.New(errPrefix + "the request is not valid")
	// ErrReservation wraps the exposure meter's refusal of a reservation (over the envelope, no envelope in the unit, not READ COMMITTED, ...). The whole decision fails closed (A1130, INV-32): nothing
	// of it is written, and the caller rolls the transaction back. The meter's own typed error is wrapped too, so errors.Is finds it.
	ErrReservation = errors.New(errPrefix + "the exposure meter refused the reservation, so the decision is not written")
	// ErrReservationNotWired is returned when a request carries a reservation and the Writer has no meter: a missing meter never reads as no reservation (A1130).
	ErrReservationNotWired = errors.New(errPrefix + "the request carries a reservation and the writer has no exposure meter")
	// ErrGrantsNeedAllow is returned when steps are given for a decision that is not an ALLOW (INV-25: a grant comes only from an ALLOW).
	ErrGrantsNeedAllow = errors.New(errPrefix + "grants are issued only for an ALLOW decision")
	// ErrNoEvaluatedBasis is returned for a decision that has no complete evaluated basis (no evidence snapshot or no policy). decision-record.v2 requires both.
	ErrNoEvaluatedBasis = errors.New(errPrefix + "the decision has no evaluated evidence and policy basis, which the record requires")
	// ErrUnsupported is returned for an outcome the writer does not map yet (CLARIFY).
	ErrUnsupported = errors.New(errPrefix + "this outcome is not written yet")
	// ErrDecisionConflict is returned when a decision is already stored for the same input tuple and the new evaluation disagrees with it (INV-21: the same input
	// gives the same decision). Nothing is written and nothing of either decision is returned; the error carries no content of the decision.
	ErrDecisionConflict = errors.New(errPrefix + "the stored decision for this input does not agree with the new evaluation")
	// ErrConfirmationNotValid is returned when the confirmation an ALLOW names does not exist for the tenant, has expired by the database's clock, or was given for another action than
	// the one the ALLOW's step carries (the eight values of SoT 43.2a). The caller cannot tell which: the three are one answer, so no outward answer tells an attacker which.
	ErrConfirmationNotValid = errors.New(errPrefix + "the confirmation is not valid for this action")
	// ErrDeclinedRequestNotValid is returned when the declined request a REJECT DECLINED_BY_APPROVER names is not a confirmation request of this tenant and of this decision's intent (A507).
	// The caller cannot tell which: an absent request, another tenant's and another intent's are one answer.
	ErrDeclinedRequestNotValid = errors.New(errPrefix + "the declined request is not valid for this decision")
	// ErrConfirmationPlanMismatch is returned when the confirmation an ALLOW follows was given for another plan than the one its steps carry (A230).
	ErrConfirmationPlanMismatch = errors.New(errPrefix + "the confirmation was given for another plan")
	// ErrWritesDisabled is returned when the tenant's kill switch is on and the decision would issue grants (REQ-EXE-008, REQ-OPS-002; the contract's WRITES_DISABLED, errors.v3).
	// Nothing is written: no decision record, no grant, no event. A decision with no write step is not refused.
	ErrWritesDisabled = errors.New(errPrefix + "the tenant's kill switch is on: no grant is issued")
	// ErrConfirmationSpent is returned when the confirmation event the request names has already been spent by another decision of the tenant (INV-17: a given
	// confirmation is used once). Nothing is written; the caller rolls back.
	ErrConfirmationSpent = errors.New(errPrefix + "the confirmation was already spent by another decision")
	// ErrDispositionRequired is returned when a decision that carries steps, an ALLOW that issues grants, names no disposition (REQ-TRU-010, INV-25; ruling A317 to A328, interim): every
	// grant-issuing action decision links its ESCALATE disposition. Nothing is written.
	ErrDispositionRequired = errors.New(errPrefix + "a decision that issues grants must name its escalation disposition")
	// ErrDispositionWithoutSteps is returned when a decision that carries no step names a disposition (A503, REQ-TRU-010): the link belongs to an escalation action decision, which has
	// steps, so a disposition on a decision with none is a mistake of the caller and is refused before anything is written.
	ErrDispositionWithoutSteps = errors.New(errPrefix + "a decision with no step must not name a disposition")
	// ErrConfirmationRequestOpen is returned when the action (intent, capability, target) of a CONFIRM already has a request that is neither answered nor expired on the database clock
	// (A552): a fresh request may supersede only a closed one. Nothing was written.
	ErrConfirmationRequestOpen = errors.New(errPrefix + "the action already has an open confirmation request")
	// ErrRoundAsked is returned for a CLARIFY whose round of the slot another decision of the conversation has already asked: two turns were evaluated at once and the other was written first
	// (REQ-AMB-006, INV-21). Nothing of this one is written.
	ErrRoundAsked = errors.New(errPrefix + "another decision has already asked this round of the slot")
	// ErrDispositionNotValid is returned when a decision names a disposition that is not an existing ESCALATE decision of the same tenant (REQ-TRU-010). The caller cannot tell
	// which of the three it is: a missing decision, another tenant's and one with another outcome are one answer. Nothing is written.
	ErrDispositionNotValid = errors.New(errPrefix + "the disposition is not an existing escalation decision of the tenant")
	// ErrStepOutsideEscalation is returned when a decision that names its ESCALATE disposition carries a step whose capability is not one of the pack's escalation plan (REQ-TRU-010,
	// INV-25): an escalation disposition authorises the escalation plan's write steps and nothing else. Nothing is written.
	ErrStepOutsideEscalation = errors.New(errPrefix + "a step is not a capability of the escalation plan")
)

// EscalationSet is the capability IDs of the pack's escalation plan: the only writes an ESCALATE disposition authorises (REQ-TRU-010). The composition root builds it from pack
// data; this package holds no capability ID of its own (INV-14, SoT 51). The zero value is the empty set, under which no step is allowed after a disposition.
type EscalationSet struct{ ids map[string]struct{} }

// NewEscalationSet builds a set from capability IDs.
func NewEscalationSet(ids ...string) EscalationSet {
	s := EscalationSet{ids: make(map[string]struct{}, len(ids))}
	for _, id := range ids {
		s.ids[id] = struct{}{}
	}
	return s
}

// Contains reports whether the capability is one of the escalation plan.
func (s EscalationSet) Contains(capabilityID string) bool {
	_, ok := s.ids[capabilityID]
	return ok
}

// IDs makes the decision ID.
type IDs interface {
	ID(prefix string) (string, error)
}

// Writer writes Decision Records and grants.
type Writer struct {
	Signer     grants.Signer // Trust's signer (trust.ed25519.<N>): it signs the Decision Records; the Issuer holds the same one for grants
	Issuer     *grants.Issuer
	Appender   *chain.Appender
	Clock      clock.Clock
	IDs        IDs
	Escalation EscalationSet // the pack's escalation plan capabilities, from the composition root (REQ-TRU-010); empty means no step may follow a disposition
	// ConfirmationTTLCeiling is the most a confirmation request may live (A561, A724): the pack's `confirmation_ttl_ceiling_ms`, from the composition root. Zero or negative: no CONFIRM
	// request is written (a missing ceiling never reads as no ceiling).
	ConfirmationTTLCeiling time.Duration
	RecordLifetime         time.Duration // how long a record is usable after issued_at (ruling A13); from configuration, never a literal here
	// Reserver is the exposure meter (trust/exposure.Meter on Trust's own login). A request that carries a reservation is refused with ErrReservationNotWired when it is nil.
	Reserver Reserver
	// Handoffs answers which handoff setting an ESCALATE is bound to (EXE-18, TRU-25). The composition always sets it; a Writer built without one writes no binding, so nothing of that ESCALATE can be delivered.
	Handoffs HandoffSettings
	// HandoffModes gives the mode the ESCALATE names (EXE-18; A1855). Nil, which only a test uses, names none, and such a handoff is never opened.
	HandoffModes HandoffModes
	// Modes is the mode gate of grant issuance (TRU-21): asked for each write step before the first statement that writes, and told to bind each grant it issues. The composition always sets it; a
	// Writer built without one issues grants with no mode check, which only a test of another rule does (cmd/core refuses to build one).
	Modes ModeGate
	// Freezes is the freeze row over the Record (RES-02). A request that carries a freeze is refused with ErrFreezeNotWired when it is nil.
	Freezes FreezeRows
	// Outage is told when Trust cannot sign a Decision Record or a grant, and when it can again (SEC-24, A2133). Optional: nil reports nothing. Its failure is joined to the signing failure and never
	// changes what the writer did: the decision or the step is refused either way.
	Outage signoutage.Port
}

// Reserver takes room in the exposure meter inside the caller's transaction and appends EXPOSURE_RESERVED there (A1130). *exposure.Meter is the implementation.
type Reserver interface {
	ReserveIn(ctx context.Context, tx pgx.Tx, r exposure.ReserveRequest) (exposure.Result, error)
}

// Reservation is the room one decision takes in the exposure meter: a magnitude of at least 1 in a pack-declared unit. The caller builds it from the finality table's `Reserve` and the pack's unit;
// the recorder holds no unit and no number of its own (INV-14, AGENT-16).
type Reservation struct {
	Unit      string // a pack unit id or a currency code (money.v2); the database checks no list of units
	Magnitude int64
}

// Request is one decision to write. The identifiers come from the admitted intent and the session, the basis from the evaluation, nothing from the caller's
// own claim about what was evaluated (TRU-13).
type Request struct {
	TenantID              string
	CorrelationID         string
	IntentID              string
	IntentHash            contracts.CommonV1Hash
	DispositionDecisionID string // an action decision names its ESCALATE disposition (REQ-TRU-010); empty otherwise
	PolicyID              string // which policy the record and the grants bind when the basis names several; may be empty with one
	Decision              decide.Decision
	Evaluated             *decide.BasisBuilder
	ConfirmationPlanHash  contracts.CommonV1Hash // the plan hash the confirmation was given for (A230); the writer refuses an ALLOW whose steps carry another
	ConfirmationEventID   string                 // the given confirmation an ALLOW follows (cfe_...); empty when none was required. The writer spends it once, in this transaction
	Steps                 []grants.Step          // one grant per write plan step, ALLOW only; tenant, correlation, decision, intent hash and policy are set by the writer
	// StepReservations is index-aligned with Steps (nil: that step reserves nothing), and has the length of Steps when it is set. A decision reserves ONCE, at the first step that carries a reservation
	// (A1130): the room is taken in this transaction, right before that step's grant is issued, so DECISION_MADE, the grants of the steps before it, EXPOSURE_RESERVED and the later grants are one
	// atomic write. A second non-nil entry is ErrRequest (one reservation per decision); a meter that refuses fails the whole decision (ErrReservation). A stored decision (a replay) reserves nothing again.
	StepReservations []*Reservation
	// ConfirmationRequest is the request a CONFIRM decision creates, written with the decision in one transaction (EC-E16); nil for a CONFIRM that names an already open request,
	// and for every other outcome (any other outcome that carries one is ErrRequest).
	ConfirmationRequest *NewConfirmationRequest
	// DeclinedRequestID is the confirmation request (cfr_...) a REJECT DECLINED_BY_APPROVER rests on; empty for every other decision, and any other outcome that names one is ErrRequest
	// (A366). With a confirmation an ALLOW follows, it is the confirmation state of the decision, which the single-decision key of the input tuple includes.
	DeclinedRequestID string
	// RefusedRequestID is the confirmation request (cfr_...) whose ACCEPT Trust refused because the binding it was given for no longer matches the decision (INV-25, A897: the request and what the
	// approver saw were changed after approval). Only a REJECT names one, and never together with DeclinedRequestID. The writer rests the REJECT on that request, as a decline does, and appends
	// SECURITY_EVENT CONFIRMATION_REFUSED in the same transaction, right after DECISION_MADE.
	RefusedRequestID string
	// RefusalReason is the refusal_reason of that SECURITY_EVENT (TRU-23): empty is CONFIRMATION_BINDING_MISMATCH (A897), the only value before TRU-23; otherwise confirm.RefusalReasonKnown. It is
	// ErrRequest to name one without a RefusedRequestID.
	RefusalReason string
	// ConfirmationBindingEvidenceHash is the evidence component of the binding of the confirmation an ALLOW follows (A435): the content digest of the evidence the decision used, which the
	// writer needs to recompute that binding (the contract's field is still named evidence_set_hash). It is NOT the grant's evidence_set_hash: a step's EvidenceSetHash stays the snapshot's
	// set hash, and neither the grant nor the Decision Record carries this value. Required, in the Hash form, for an ALLOW that follows a confirmation; named with no confirmation it is ErrRequest.
	ConfirmationBindingEvidenceHash contracts.CommonV1Hash
	// TurnID and PrincipalID are the key of an early decision (A581, A590; interim, relayed): the client's request ID of the turn (a lower-case UUID) and the verified principal of the
	// session (TurnPrincipalID). They are required for an ESCALATE reached before the evidence and the policy were evaluated (an incomplete basis, recorded with the three basis members null, A574, A577,
	// A663) and named by no other decision: any other request that names one is ErrRequest. A REJECT of a later step answers no turn: the intake makes a UUID version 8 from the step (A1955).
	TurnID          string
	TurnPrincipalID string // the verified principal of the turn, a key member: never an actor of the Record (INV-12; the events are written as core-trust)
	// Clarification is what a CLARIFY decision needs besides its question (A563, A786): the slot it asks about, the candidate set an OPTIONS or ATTRIBUTE question offers, its expiry and its
	// round. Required for a CLARIFY and for no other outcome (any other outcome that carries one is ErrRequest). The writer mints the clr_ ID.
	Clarification *NewClarification
	// PlanInputs are the inputs the plan of an ALLOW that has write steps is recomputed from (A917, A1009; migration 0058): the capabilities the planner was asked to plan, the policy params
	// of the winning PERMIT rule of each, the facts a continuation learned and the SLA phase of the evaluation. The writer stores them in the decision's own transaction, as Trust's
	// login; Execution's plan source reads them and refuses a decision with none. Required for an ALLOW with steps and for no other decision (anything else that carries them is ErrRequest).
	PlanInputs *PlanInputs
	// PlanCreated is the plan of an ALLOW with write steps, for its PLAN_CREATED event (PLN-03; plan_created.go). Any other decision that carries one is ErrRequest.
	PlanCreated *PlanCreated
	// Resolution is the candidate ranking of this evaluation (T7 to T9), when the evaluation ranked candidates; nil when it did not (A1290). The Writer appends CANDIDATES_RESOLVED with the decision.
	Resolution *ResolutionRequest
	// HandoffCapabilityID is the capability an ESCALATE is about, when the intent or the step names one (EXE-18): the setting of that capability, else the tenant's default, is the one the handoff is bound to.
	HandoffCapabilityID string
	// HandoffStepOf is the ESCALATE disposition whose step this ESCALATE was reached on: such an ESCALATE is not a handoff of its own. Empty for every other decision.
	HandoffStepOf string
	// HandoffMatter is what an ESCALATE of its own says of the matter it hands off, for the console to show (EXE-18; AGENT-13, A2044).
	HandoffMatter HandoffMatter
	// Reconciliation is the reconciliation of this evaluation (T10), when the evaluation reconciled; nil when it did not (A1290). The Writer appends STATE_RECONCILED with the decision.
	Reconciliation *ReconciliationRequest
	// WriteNeeded is whether the request led to a write, as T3 asked the pack's rule (A2026). The Writer records it in DECISION_MADE (record-event.v4 minor 4.15), never in the signed Decision Record.
	// nil is "the evaluation never asked" (an early decision): nothing is recorded, never false. A request that carries a write step and says false contradicts itself (ErrRequest); one that carries a
	// step and leaves it nil needed a write.
	WriteNeeded *bool
	// SLAEvaluations are the clocks this evaluation evaluated (T12); empty when it evaluated none (TRU-06). The Writer appends one SLA_EVALUATED for each, with the decision.
	SLAEvaluations []SLARequest
	// Freeze is the freeze row of the target when that reconciliation is a contradiction or a confirmed compensation; nil otherwise (RES-02, A794). The Writer appends it with the decision.
	Freeze *reconcile.FreezeSet
}

// PlanInputs is the row of decision_plan_inputs of an ALLOW decision, as plain values.
type PlanInputs struct {
	Capabilities []string
	PolicyParams map[string]map[string]string
	Facts        map[string]string
	SLAPhase     string
}

// NewClarification is the caller's part of a clarification (clarification.v1): the question itself is the decision's (decide.Clarification).
type NewClarification struct {
	Slot                string // the slot the question is about (a slot name)
	CandidateSetID      string // cns_..., for OPTIONS and ATTRIBUTE; empty for SLOT
	CandidateSetVersion int64  // for OPTIONS and ATTRIBUTE; zero for SLOT
	ExpiresAt           int64  // Unix seconds, on the writer's clock: after it the question is refused (A591)
	Round               int    // 1-based; at most 2 per slot (the contract's bound)
}

// Result is what was written.
type Result struct {
	Record contracts.DecisionRecordV2
	Grants []contracts.DecisionGrantV1
	// GrantsV2 are the decision-grant.v2 grants of the governed steps (A1116, A1086): a step carrying a Slot is issued one and no v1 grant. A write's grants are Grants and GrantsV2 together, one per step.
	GrantsV2 []contracts.DecisionGrantV2
	// ConfirmationRequestID is the cfr_ ID the writer minted for Request.ConfirmationRequest; empty when none was asked for, and empty when a stored decision of the same input was
	// returned (A186): that decision's request, if it created one, is in the Record.
	ConfirmationRequestID string
	// ClarificationID is the clr_ ID the writer minted for a CLARIFY; empty for every other outcome and when a stored decision of the same input was returned (A186).
	ClarificationID string
	// Shadow is true when the capability the decision asked about is in SHADOW (A2026): the decision is recorded as the one Trust would have made, and no grant was issued, no exposure was reserved,
	// no confirmation request was made and nobody is prompted. A replay of such a decision says it too. The caller must not act on the decision: there is nothing to dispatch.
	Shadow bool
	// Unopenable is set when this call wrote an ESCALATE whose handoff nobody can open (A2121). It is nil when a stored decision of the same input was returned, so each one is told once.
	Unopenable *HandoffUnopenable
}

var (
	tenantRe        = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	correlationRe   = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	intentRe        = regexp.MustCompile(`^int_[0-9A-Za-z]{2,32}$`)
	hashRe          = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	snapshotRe      = regexp.MustCompile(`^evs_[0-9A-Za-z]{2,32}$`)
	packVersionRe   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	packRe          = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	decisionRe      = regexp.MustCompile(`^dec_[0-9A-Za-z]{2,32}$`)
	confirmRe       = regexp.MustCompile(`^cfe_[0-9A-Za-z]{2,32}$`)
	turnRe          = regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\z`) // the client's request ID of the turn: a lower-case UUID
	principalRe     = regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`)
	clarificationRe = regexp.MustCompile(`^clr_[0-9A-Za-z]{2,32}$`)
	unitRe          = regexp.MustCompile(`^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$`) // money.v2 CurrencyCode or PackUnit
)

// Write checks the request, then in tx: appends POLICY_EVALUATED, or POLICY_NO_RULE_MATCHED, for each policy version evaluated (TRU-08), SLA_EVALUATED for each clock evaluated (TRU-06) and DECISION_MADE, with TRUST_REFUSED after it for a REJECT (TRU-14), inserts the signed record, and for each step issues, inserts and records a grant. It never
// commits or rolls back; on any error the caller must roll back.
func (w *Writer) Write(ctx context.Context, tx pgx.Tx, r Request) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if w.Signer == nil || w.Issuer == nil || w.Appender == nil || w.Clock == nil || w.IDs == nil || w.RecordLifetime <= 0 {
		return Result{}, fmt.Errorf("%swriter is not configured", errPrefix)
	}
	d := r.Decision
	basis, policy, early, err := w.check(r)
	if err != nil {
		return Result{}, err
	}
	if r.WriteNeeded != nil && !*r.WriteNeeded && len(r.Steps) > 0 {
		return Result{}, fmt.Errorf("%w: a decision that carries a write step needed a write", ErrRequest)
	}
	if err := w.checkStateEvents(r); err != nil {
		return Result{}, err
	}
	if err := checkHandoff(r); err != nil {
		return Result{}, err
	}
	if err := checkSLAEvaluations(r); err != nil {
		return Result{}, err
	}
	if w.Reserver == nil && slices.ContainsFunc(r.StepReservations, func(x *Reservation) bool { return x != nil }) {
		return Result{}, ErrReservationNotWired
	}
	// A confirmation an ALLOW follows is bound to the action of the ALLOW's own step (SoT 43.2a): the binding is computed here, from the step, never taken from the caller; the database refuses
	// the spend unless the confirmation was given for exactly this binding.
	var binding string
	if d.Outcome() == decide.Allow && r.ConfirmationEventID != "" {
		// A1337: a request that was made with a packet is bound to its hash (the ninth value), read from the request the stored answer answers; a request with none keeps the eight values.
		var packetHash string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(q.approval_packet_hash, '') FROM confirmation_answer a JOIN confirmation_request q ON q.tenant_id = a.tenant_id AND q.confirmation_request_id = a.confirmation_request_id
			WHERE a.tenant_id = $1 AND a.confirmation_event_id = $2`, r.TenantID, r.ConfirmationEventID).Scan(&packetHash); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Result{}, fmt.Errorf("%sread the packet the confirmation was given for: %w", errPrefix, err)
		}
		if binding, err = bindingOf(r, basis, packetHash); err != nil {
			return Result{}, fmt.Errorf("%w: the confirmation's binding cannot be computed: %v", ErrRequest, err)
		}
		// The resolution the spend needs is the stored answer's: an ACCEPT of a request of this tenant, bound to the request's own binding hash (so the database still compares it with the ALLOW's own
		// step) and to the request's own expiry. No answer, a DECLINE or another tenant's answer inserts nothing, and the spend below is then refused as not valid. A replay finds its row.
		if _, err := tx.Exec(ctx, `INSERT INTO confirmation_resolution (tenant_id, confirmation_event_id, confirmation_request_id, binding_hash, accepted_at, expires_at)
			SELECT a.tenant_id, a.confirmation_event_id, a.confirmation_request_id, q.binding_hash, a.answered_at, q.expires_at
			FROM confirmation_answer a JOIN confirmation_request q ON q.tenant_id = a.tenant_id AND q.confirmation_request_id = a.confirmation_request_id
			WHERE a.tenant_id = $1 AND a.confirmation_event_id = $2 AND a.response = 'ACCEPT' ON CONFLICT DO NOTHING`, r.TenantID, r.ConfirmationEventID); err != nil {
			return Result{}, fmt.Errorf("%srecord the confirmation: %w", errPrefix, err)
		}
	}
	// A186: one decision per full input tuple. Writers of one input are serialised, the stored decision (if any) is read, and only a tuple with none is written.
	key := inputKey{tenant: r.TenantID, intentID: r.IntentID, intentHash: string(r.IntentHash), snapshot: basis.EvidenceSnapshotID, policy: policy}
	if early {
		// A581, A590: an early decision holds no snapshot and no policy, and is keyed by the turn and the verified principal instead (migration 0040).
		key = inputKey{tenant: r.TenantID, intentID: r.IntentID, intentHash: string(r.IntentHash), turn: r.TurnID, principal: r.TurnPrincipalID}
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key.lockName()); err != nil {
		return Result{}, fmt.Errorf("%slock the input: %w", errPrefix, err)
	}
	// REQ-EXE-008, REQ-OPS-002: while the tenant's kill switch is on, no grant is issued. The switch is read here, on the caller's transaction (Write holds no other connection), at the
	// write itself and before the first statement that writes, so a refusal leaves nothing behind. It is the tenant of the request, which the database ties to the login, and only a
	// decision with steps is refused: a read, an explanation or a refusal has no grant and records as before. A switch that cannot be read is an error, never "off".
	if len(r.Steps) > 0 {
		var killed bool
		if err := tx.QueryRow(ctx, `SELECT kill_switch FROM tenant WHERE tenant_id = $1`, r.TenantID).Scan(&killed); err != nil {
			return Result{}, fmt.Errorf("%sread the kill switch: %w", errPrefix, err)
		}
		if killed {
			return Result{}, ErrWritesDisabled
		}
		if err := refuseIfScopeEngaged(ctx, tx, r.TenantID, r.Steps); err != nil { // the scoped brake (EXE-12): a capability or a principal, narrower than the tenant
			return Result{}, err
		}
	}
	// TRU-21: the capability's mode setting. Every step is asked before the first statement that writes, and the grant of each is bound to the setting it was issued under, below.
	var bindings []modes.Binding
	var shadow error // set when the capability is in SHADOW (A2026): the decision is recorded and issues nothing
	var mode string  // the write mode DECISION_MADE records; empty when none was asked about
	writeNeeded := r.WriteNeeded
	if writeNeeded == nil && len(r.Steps) > 0 {
		needed := true // a decision with a write step needed a write
		writeNeeded = &needed
	}
	if len(r.Steps) > 0 && w.Modes != nil {
		sm, err := w.authorizeSteps(ctx, tx, r)
		if err != nil {
			return Result{}, err
		}
		bindings, shadow = sm.bindings, sm.shadow
		if sm.known {
			mode = writeModeName(sm.lowest)
		}
	} else if len(r.Steps) == 0 && r.ConfirmationRequest != nil && writeNeeded != nil && *writeNeeded && w.Modes != nil {
		// A CONFIRM has no step, so the capability it asks the approver about is the one whose mode counts. A SHADOW capability prompts nobody (SoT v1.18 §39), so no request is made for it.
		rd, ok := w.Modes.(ModeReader)
		if !ok { // a gate that cannot say what mode the capability is in cannot say it is not SHADOW: no request is made (INV-03, AGENT-20; SR on #1797)
			return Result{}, fmt.Errorf("%smode gate, the capability of the confirmation: the gate cannot read a mode", errPrefix)
		}
		{
			m, configured, err := rd.Mode(ctx, tx, r.TenantID, r.ConfirmationRequest.CapabilityID)
			if err != nil {
				return Result{}, fmt.Errorf("%smode gate, the capability of the confirmation: %w", errPrefix, err)
			}
			if configured {
				mode = writeModeName(m)
				if m == modes.Shadow {
					shadow = fmt.Errorf("%w: %w", ErrModeRefused, &modes.Refusal{Code: modes.CodeModeInsufficient, Reason: "the capability is in SHADOW: nobody is prompted", InForce: modes.Shadow})
				}
			}
		}
	}
	if shadow != nil && r.ConfirmationEventID != "" {
		return Result{}, shadow // a spent confirmation belongs to an ALLOW that issues a grant, which SHADOW does not: the mode changed under the confirmation, so the old refusal stands
	}
	state, err := resolveState(ctx, tx, r)
	if errors.Is(err, errUnresolved) {
		// a confirmation that is not recorded for the tenant: the one answer the spend gives, unless the input already has an ALLOW, which a retry naming it contradicts (A233, INV-21)
		if err := w.otherState(ctx, tx, key, d.Outcome(), noState); err != nil {
			return Result{}, err
		}
		return Result{}, ErrConfirmationNotValid
	}
	if errors.Is(err, errDeclinedUnowned) {
		return Result{}, ErrDeclinedRequestNotValid
	}
	if err != nil {
		return Result{}, err
	}
	stored, found, err := w.lookup(ctx, tx, key, state, r, basis, shadow)
	if err != nil {
		return Result{}, err
	}
	if found {
		stored.Shadow = shadow != nil // the lookup refused a stored decision that holds grants, so what is left here holds none
		return stored, nil
	}
	for _, id := range []string{r.DispositionDecisionID, r.HandoffStepOf} {
		if id == "" {
			continue
		}
		if err := requireEscalationDisposition(ctx, tx, r, id); err != nil {
			return Result{}, err
		}
	}
	decisionID, err := w.IDs.ID("dec")
	if err != nil || !decisionRe.MatchString(decisionID) {
		return Result{}, fmt.Errorf("%w: decision id: %v", ErrRequest, err)
	}
	// A CLARIFY: Trust mints the clr_ ID with its own generator, on the new-decision path only (a stored decision returned above keeps its own).
	var clarificationID string
	var clarification *contracts.ClarificationV1
	if r.Clarification != nil {
		if clarificationID, err = w.IDs.ID("clr"); err != nil || !clarificationRe.MatchString(clarificationID) {
			return Result{}, fmt.Errorf("%w: clarification id: %v", ErrRequest, err)
		}
		if clarification, err = w.clarificationOf(r, clarificationID); err != nil {
			return Result{}, err
		}
	}
	// A CONFIRM that creates a request: Trust mints the ID and computes the binding hash here, never from the caller (SoT 43.2a). This is the new-decision path only, so a stored
	// decision returned above creates no second request.
	var requestID, requestBinding string
	if r.ConfirmationRequest != nil && shadow == nil { // a SHADOW decision makes no request: nobody is prompted
		if requestID, err = w.IDs.ID("cfr"); err != nil || !requestRe.MatchString(requestID) {
			return Result{}, fmt.Errorf("%w: confirmation request id: %v", ErrRequest, err)
		}
		if requestBinding, err = bindingOfRequest(r.ConfirmationRequest, ""); err != nil {
			return Result{}, fmt.Errorf("%w: the binding cannot be computed: %v", ErrRequest, err)
		}
	}
	now := w.Clock.Now().UTC()
	// The Writer records a decision that evaluated its basis (A578: an early outcome is not written here yet), so the three members are set; they are pointers because decision-record.v2 lets
	// an early outcome hold null (A574, A577).
	snapshotID, freshEvidence := contracts.CommonV1SnapshotId(basis.EvidenceSnapshotID), freshness(basis)
	basisSnapshot, basisPolicy, basisFreshness := &snapshotID, &policy, &freshEvidence
	if early {
		basisSnapshot, basisPolicy, basisFreshness = nil, nil, nil // the three required keys hold null: an outcome reached before the evaluation claims none (A574, A577)
	}
	rec := contracts.DecisionRecordV2{
		SchemaVersion: recordVersion(d), TenantId: contracts.CommonV1TenantId(r.TenantID), CorrelationId: contracts.CommonV1CorrelationId(r.CorrelationID),
		DecisionId: contracts.CommonV1DecisionId(decisionID), IntentId: contracts.CommonV1IntentId(r.IntentID), IntentHash: r.IntentHash,
		Outcome: contracts.EnumsV1DecisionOutcome(d.Outcome()), ReasonCodes: reasonCodes(d),
		Authority: contracts.DecisionRecordV2Authority{Technical: contracts.EnumsV1AuthorityResult(d.Authority().Technical), Policy: contracts.EnumsV1AuthorityResult(d.Authority().Policy),
			Business: contracts.EnumsV1AuthorityResult(d.Authority().Business)},
		EvidenceSnapshotId: basisSnapshot, PolicyVersion: basisPolicy, PackVersion: basis.PackVersion,
		EvidenceFreshness: basisFreshness, EvaluatedAt: stamp(time.Unix(basis.EvaluatedAt, 0)), IssuedAt: stamp(now), ExpiresAt: stamp(now.Add(w.RecordLifetime)),
	}
	if r.DispositionDecisionID != "" {
		rec.DispositionDecisionId = contracts.Opt[contracts.CommonV1DecisionId]{Set: true, Value: contracts.CommonV1DecisionId(r.DispositionDecisionID)}
	}
	if d.Outcome() == decide.Wait {
		at := stamp(time.Unix(d.ReevaluateAt(), 0))
		rec.ReevaluateAt = &at
	}
	rec.Clarification = clarification // nil for every outcome but CLARIFY
	if rec.Sig, err = grants.SignRecordV2(w.Signer, rec); err != nil {
		err = fmt.Errorf("%ssign: %w", errPrefix, err)
		if w.Outage != nil {
			err = signoutage.Join(err, w.Outage.Refused(ctx, r.TenantID, signoutage.DecisionRecordSigning))
		}
		return Result{}, err
	}
	if w.Outage != nil {
		_ = w.Outage.Recovered(ctx, r.TenantID, signoutage.DecisionRecordSigning) // the port records its own failure; it costs the accuracy of an end time, never a decision
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return Result{}, fmt.Errorf("%smarshal: %w", errPrefix, err)
	}
	var checked contracts.DecisionRecordV2
	if err := checked.UnmarshalJSON(raw); err != nil {
		return Result{}, fmt.Errorf("%w: the record does not satisfy decision-record.v2: %w", ErrRequest, err)
	}
	versions, err := json.Marshal(policyVersions(basis))
	if err != nil {
		return Result{}, err
	}
	actor := emitter // no authenticated person causes a decision event; a person's identity comes only from the session, never from a request field (INV-12)
	decisionMade := map[string]any{"decision_id": decisionID, "decision_outcome": string(d.Outcome()), "reason_codes": reasonStrings(d), "sig_key_id": rec.Sig.KeyId}
	if !early { // an early decision binds no policy (A574)
		decisionMade["policy_id"], decisionMade["policy_version"] = r.PolicyID, policy
	}
	if r.DispositionDecisionID != "" {
		decisionMade["disposition_decision_id"] = r.DispositionDecisionID // the ESCALATE disposition this decision links (A503): the Record shows the link without the decision table
	}
	if binding != "" {
		// PERD 32.2 has no spend event type, so the spend is shown by the two events of the same transaction: the decision names the confirmation it spent and the binding it was spent against,
		// and each grant names the event it follows. A decision with no confirmation carries neither member.
		decisionMade["confirmation_event_id"], decisionMade["confirmation_binding_hash"] = r.ConfirmationEventID, binding
	}
	if clarificationID != "" {
		decisionMade["clarification_id"] = clarificationID // the Record shows the question without the decision table
	}
	if writeNeeded != nil { // A2026: the Record event says whether a write was needed and the mode in force; the signed Decision Record carries neither
		decisionMade["write_needed"] = *writeNeeded
		if *writeNeeded && mode != "" {
			decisionMade["mode"] = mode
		}
	}
	if requestID != "" {
		decisionMade["confirmation_request_id"] = requestID
	} else if state != "" {
		decisionMade["confirmation_request_id"] = state // the request this decision rests on (A366): an ALLOW's spent confirmation resolved it, a REJECT's was declined
	}
	unopenable, err := w.bindHandoff(ctx, tx, r, decisionMade)
	if err != nil {
		return Result{}, err
	}
	if err := w.appendStateEvents(ctx, tx, r); err != nil { // A1290: the steps' own events come first and commit with the decision, or not at all (EC-E16)
		return Result{}, err
	}
	if err := w.appendPolicyEvaluated(ctx, tx, r, decisionID); err != nil { // TRU-08
		return Result{}, err
	}
	if err := w.appendSLAEvaluations(ctx, tx, r); err != nil { // TRU-06
		return Result{}, err
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: "DECISION_MADE", ObjectRef: decisionID,
		Payload: decisionMade, SchemaVersion: "4.15"}); err != nil {
		return Result{}, fmt.Errorf("%sappend DECISION_MADE: %w", errPrefix, err)
	}
	if r.RefusedRequestID != "" {
		if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: "SECURITY_EVENT", Kind: "CONFIRMATION_REFUSED",
			ObjectRef: r.RefusedRequestID, Payload: map[string]any{"decision_id": decisionID, "confirmation_request_id": r.RefusedRequestID, "refusal_reason": refusalReason(r.RefusalReason)}}); err != nil {
			return Result{}, fmt.Errorf("%sappend SECURITY_EVENT: %w", errPrefix, err)
		}
	}
	if err := w.appendTrustRefused(ctx, tx, r, decisionID); err != nil { // TRU-14
		return Result{}, err
	}
	var disposition *string
	if r.DispositionDecisionID != "" {
		disposition = &r.DispositionDecisionID
	}
	var rests *string // the confirmation state of the key (A366, migration 0034): NULL for a decision that rests on no confirmation
	if state != "" {
		rests = &state
	}
	var turn, principal *string // the key of an early decision (A581, A590; migration 0040): NULL for every other decision
	if early {
		turn, principal = &r.TurnID, &r.TurnPrincipalID
	}
	if _, err := tx.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, disposition_decision_id, intent_hash, policy_versions_json, sig_key_id, sig_value, confirmation_request_id, turn_id, principal_id)
		VALUES ($1, $2, $3::jsonb, $4, $5, $6, $7::jsonb, $8, $9, $10, $11, $12)`,
		decisionID, r.TenantID, string(raw), string(d.Outcome()), disposition, string(r.IntentHash), string(versions), rec.Sig.KeyId, rec.Sig.Value, rests, turn, principal); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == pgForeignKeyViolation && pg.ConstraintName == dispositionKey {
			return Result{}, ErrDispositionNotValid // the database's own refusal, behind the check above
		}
		if pg != nil && pg.Code == pgUniqueViolation && pg.ConstraintName == questionRoundKey {
			return Result{}, ErrRoundAsked
		}
		return Result{}, fmt.Errorf("%sinsert decision record: %w", errPrefix, err)
	}
	// The question of a CLARIFY is an event of the same transaction, right after the decision (record first, EC-E16): it commits with the decision or not at all. The payload is the id, the
	// decision, the slot, the mode, the round and the expiry: identifiers, a slot name, an enum, a count and a timestamp, never the labels (A184, AGENT-13).
	if clarificationID != "" {
		if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: "CLARIFICATION_REQUESTED",
			ObjectRef: clarificationID, Payload: clarificationRequested(clarification, decisionID)}); err != nil {
			return Result{}, fmt.Errorf("%sappend CLARIFICATION_REQUESTED: %w", errPrefix, err)
		}
	}
	// The confirmation request of a CONFIRM is a row and an event of the same transaction, right after the decision (record first, EC-E16): both commit with the decision or not at all
	// (A552). The row is written first so that the event carries the expiry the row has, which is the database's clock plus the TTL.
	if requestID != "" {
		// A1337: the packet is built first, in this transaction, with the request id already minted and the deadline from the database's clock; its hash is the ninth value of the binding,
		// so the request is bound to the one packet its approver will be shown. A request with no packet spec keeps the eight-value binding byte for byte.
		// The TTL is read from the writer's clock once and serves the packet and the request both: two readings could straddle a second, and the request's deadline would then be a
		// second shorter than the packet's, which 0071 refuses (gw1-run-94).
		ttl := r.ConfirmationRequest.ExpiresAt - w.Clock.Now().Unix()
		var packet builtPacket
		if r.ConfirmationRequest.Packet != nil {
			if packet, err = w.buildPacket(ctx, tx, r, requestID, decisionID, ttl); err != nil {
				return Result{}, err
			}
			if requestBinding, err = bindingOfRequest(r.ConfirmationRequest, packet.Hash); err != nil {
				return Result{}, fmt.Errorf("%w: the binding cannot be computed: %v", ErrRequest, err)
			}
		}
		expires, err := w.insertRequest(ctx, tx, r, requestID, requestBinding, packet.Hash, d.IntentVersion(), ttl)
		if err != nil {
			return Result{}, err
		}
		if packet.Hash != "" {
			if err := w.storePacket(ctx, tx, r.TenantID, requestID, packet); err != nil {
				return Result{}, err
			}
		}
		if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: "CONFIRMATION_REQUESTED",
			ObjectRef: requestID, Payload: confirmationRequested(r.ConfirmationRequest, requestID, decisionID, requestBinding, packet.Hash, expires)}); err != nil {
			return Result{}, fmt.Errorf("%sappend CONFIRMATION_REQUESTED: %w", errPrefix, err)
		}
	}
	// A given confirmation is spent once, by the ALLOW it authorised, in this transaction. The decision row above is newly written (a stored one was returned
	// earlier), so a retry never reaches this insert. The unique key is the single-use rule; a second spend is the typed error and the caller rolls back.
	if binding != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO confirmation_spend (tenant_id, confirmation_event_id, decision_id, plan_hash, binding_hash) VALUES ($1, $2, $3, $4, $5)`,
			r.TenantID, r.ConfirmationEventID, decisionID, string(r.ConfirmationPlanHash), binding); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == pgUniqueViolation && pg.ConstraintName == confirmationEventKey {
				return Result{}, ErrConfirmationSpent
			}
			if errors.As(err, &pg) && pg.ConstraintName == confirmationValid {
				return Result{}, ErrConfirmationNotValid
			}
			return Result{}, fmt.Errorf("%sspend the confirmation: %w", errPrefix, err)
		}
	}
	if r.PlanInputs != nil {
		// A917, A1009: the plan inputs are stored in the decision's own transaction, right after the decision, so that the decision, its inputs and its grants commit together or not at all.
		caps, params, facts := r.PlanInputs.Capabilities, r.PlanInputs.PolicyParams, r.PlanInputs.Facts
		if caps == nil {
			caps = []string{}
		}
		if params == nil {
			params = map[string]map[string]string{}
		}
		if facts == nil {
			facts = map[string]string{}
		}
		cj, err1 := json.Marshal(caps)
		pj, err2 := json.Marshal(params)
		fj, err3 := json.Marshal(facts)
		if err := errors.Join(err1, err2, err3); err != nil {
			return Result{}, fmt.Errorf("%smarshal the plan inputs: %w", errPrefix, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase) VALUES ($1, $2, $3::jsonb, $4::jsonb, $5::jsonb, $6)`,
			r.TenantID, decisionID, string(cj), string(pj), string(fj), r.PlanInputs.SLAPhase); err != nil {
			return Result{}, fmt.Errorf("%sinsert the plan inputs: %w", errPrefix, err)
		}
	}
	if err := w.appendPlanCreated(ctx, tx, r, decisionID); err != nil {
		return Result{}, err
	}
	res := Result{Record: rec, ConfirmationRequestID: requestID, ClarificationID: clarificationID, Shadow: shadow != nil, Unopenable: unopenable}
	reserved := false
	steps := r.Steps
	if shadow != nil {
		steps = nil // SHADOW: the decision is recorded and no grant is issued, no exposure is reserved and no binding is stored (A2026)
	}
	for i, s := range steps {
		if !reserved && i < len(r.StepReservations) && r.StepReservations[i] != nil {
			// A1130: the room is taken in this transaction, at the first step that carries a reservation and before its grant is issued; a refusal fails the whole decision closed (INV-32).
			if _, err := w.Reserver.ReserveIn(ctx, tx, exposure.ReserveRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, DecisionID: decisionID,
				Unit: r.StepReservations[i].Unit, Magnitude: r.StepReservations[i].Magnitude}); err != nil {
				return Result{}, fmt.Errorf("%w: %w", ErrReservation, err)
			}
			reserved = true
		}
		s.TenantID, s.CorrelationID, s.DecisionID, s.IntentHash, s.PolicyID = r.TenantID, r.CorrelationID, decisionID, r.IntentHash, r.PolicyID
		s.ConfirmationEventID = r.ConfirmationEventID // the grant follows the confirmation the decision spent; the caller's own claim on the step is not used
		g, err := w.issue(d, s)
		if err != nil {
			err = fmt.Errorf("%sgrant %d: %w", errPrefix, i, err)
			if w.Outage != nil && errors.Is(err, grants.ErrSign) {
				err = signoutage.Join(err, w.Outage.Refused(ctx, r.TenantID, signoutage.GrantIssuance))
			}
			return Result{}, err
		}
		if w.Outage != nil {
			_ = w.Outage.Recovered(ctx, r.TenantID, signoutage.GrantIssuance) // the port records its own failure; it costs the accuracy of an end time, never a grant
		}
		if _, err := tx.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, $10)`,
			g.id, r.TenantID, decisionID, g.nonce, string(g.doc), g.policyID, g.policyVersion, g.expires, g.sigKeyID, g.sigValue); err != nil {
			return Result{}, fmt.Errorf("%sinsert grant %d: %w", errPrefix, i, err)
		}
		if bindings != nil {
			if err := w.Modes.Bind(ctx, tx, r.TenantID, g.id, bindings[i]); err != nil {
				return Result{}, fmt.Errorf("%sbind grant %d to its mode setting: %w", errPrefix, i, err)
			}
		}
		if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: "GRANT_ISSUED", ObjectRef: g.id,
			Payload: grantIssued(g, decisionID, r.ConfirmationEventID)}); err != nil {
			return Result{}, fmt.Errorf("%sappend GRANT_ISSUED %d: %w", errPrefix, i, err)
		}
		if g.v2 != nil {
			res.GrantsV2 = append(res.GrantsV2, *g.v2)
		} else {
			res.Grants = append(res.Grants, *g.v1)
		}
	}
	return res, nil
}

// checkReservations refuses, before anything is written, a request whose reservations do not line up with its steps: more entries than steps, an entry with no step, a unit or a magnitude that is
// not the contract's, or a second reservation (one reservation per decision, at the first reserving step, A1130).
func checkReservations(r Request) error {
	if r.PlanInputs != nil && (len(r.Steps) == 0 || len(r.PlanInputs.Capabilities) == 0 || r.PlanInputs.SLAPhase == "") {
		return fmt.Errorf("%w: plan inputs belong to a decision with write steps, and name a capability and an SLA phase", ErrRequest)
	}
	if err := checkPlanCreated(r); err != nil {
		return err
	}
	if len(r.StepReservations) == 0 {
		return nil
	}
	if len(r.StepReservations) != len(r.Steps) {
		return fmt.Errorf("%w: a reservation list has one entry per step", ErrRequest)
	}
	n := 0
	for _, x := range r.StepReservations {
		if x == nil {
			continue
		}
		if n++; n > 1 {
			return fmt.Errorf("%w: a decision reserves once, at its first reserving step", ErrRequest)
		}
		if !unitRe.MatchString(x.Unit) || x.Magnitude < 1 {
			return fmt.Errorf("%w: a reservation names a unit and a magnitude of at least 1", ErrRequest)
		}
	}
	return nil
}

// signedPart is the grant document as it is stored in decision_grant.json: the document without its sig member. That is the part the signature covers and the form Execution
// decodes (controller.Grant, strictly, and rebuilds its canonical JSON from it). The signature itself is stored in sig_key_id and sig_value, and lookup puts it back.
func signedPart(g any) ([]byte, error) {
	raw, err := json.Marshal(g)
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	delete(doc, "sig")
	return json.Marshal(doc)
}

// check refuses what cannot be honoured before anything is written, and returns the evaluated basis, the bound policy and whether the decision is an early one (A663): an ESCALATE whose basis
// is incomplete, recorded with the three basis members null, no policy and the turn and the principal as its key. Every other decision needs a complete basis (INV-17).
func (w *Writer) check(r Request) (decide.Basis, string, bool, error) {
	switch {
	case !tenantRe.MatchString(r.TenantID), !correlationRe.MatchString(r.CorrelationID), !intentRe.MatchString(r.IntentID), !hashRe.MatchString(string(r.IntentHash)),
		r.Evaluated == nil, r.DispositionDecisionID != "" && !decisionRe.MatchString(r.DispositionDecisionID),
		r.ConfirmationEventID != "" && !confirmRe.MatchString(r.ConfirmationEventID),
		r.DeclinedRequestID != "" && (r.Decision.Outcome() != decide.Reject || !requestRe.MatchString(r.DeclinedRequestID)),
		r.RefusedRequestID != "" && (r.Decision.Outcome() != decide.Reject || !requestRe.MatchString(r.RefusedRequestID) || r.DeclinedRequestID != ""),
		r.RefusalReason != "" && (r.RefusedRequestID == "" || !confirm.RefusalReasonKnown(r.RefusalReason)): // TRU-23: a reason belongs to a refusal and is one of the two Trust knows
		return decide.Basis{}, "", false, ErrRequest
	}
	d := r.Decision
	if d.Outcome() == "" {
		return decide.Basis{}, "", false, ErrRequest
	}
	// A597, A600 (A542): a decline rests on the request it declined. A REJECT whose reason is DECLINED_BY_APPROVER that names none is refused here, before a statement is sent, so no decline
	// is stored with an empty state; every other REJECT may name none. The decision is known by its own reason codes, never by a flag of the caller.
	if d.Outcome() == decide.Reject && r.DeclinedRequestID == "" && declinedByApprover(d) {
		return decide.Basis{}, "", false, ErrRequest
	}
	if (d.Outcome() == decide.Clarify) != (r.Clarification != nil) || (d.Outcome() == decide.Clarify && d.Clarification() == nil) {
		// A563, A786: a CLARIFY carries its question (the decision's) and the caller's facts, and no other outcome carries the facts.
		return decide.Basis{}, "", false, fmt.Errorf("%w: a CLARIFY and its clarification facts go together", ErrRequest)
	}
	if len(r.Steps) > 0 && d.Outcome() != decide.Allow {
		return decide.Basis{}, "", false, ErrGrantsNeedAllow
	}
	if err := checkReservations(r); err != nil {
		return decide.Basis{}, "", false, err
	}
	if r.DispositionDecisionID == "" && slices.ContainsFunc(r.Steps, func(s grants.Step) bool { return w.Escalation.Contains(s.CapabilityID) }) {
		// An action decision with a step of the escalation plan links its disposition (REQ-TRU-010, INV-25; ruling A317 to A328, rescoped by A534, interim): the rule applies only to a decision
		// whose steps include a capability of the injected set, so a write outside the plan (the complaint write) is an ALLOW with a grant and no disposition. Only an ALLOW reaches here with steps.
		return decide.Basis{}, "", false, ErrDispositionRequired
	}
	if len(r.Steps) == 0 && r.DispositionDecisionID != "" {
		// Steps if and only if a disposition (A503): the link belongs to an escalation action decision, which has steps; the disposition decision itself names none.
		return decide.Basis{}, "", false, ErrDispositionWithoutSteps
	}
	if r.DispositionDecisionID != "" {
		// An ESCALATE disposition authorises the escalation plan's write steps and nothing else (REQ-TRU-010, INV-25). The set is the pack's, injected; an empty set allows no step.
		for _, s := range r.Steps {
			if !w.Escalation.Contains(s.CapabilityID) {
				return decide.Basis{}, "", false, ErrStepOutsideEscalation
			}
		}
	}
	if r.ConfirmationPlanHash != "" && r.ConfirmationEventID == "" {
		return decide.Basis{}, "", false, fmt.Errorf("%w: a plan hash is named with no confirmation", ErrRequest)
	}
	if r.ConfirmationBindingEvidenceHash != "" && r.ConfirmationEventID == "" {
		return decide.Basis{}, "", false, fmt.Errorf("%w: the evidence value of a binding is named with no confirmation", ErrRequest)
	}
	if d.Outcome() == decide.Allow && r.ConfirmationEventID != "" && !planMatches(r) {
		return decide.Basis{}, "", false, ErrConfirmationPlanMismatch
	}
	// A435: the evidence component of the binding of the confirmation an ALLOW follows. It is needed, in the contract's form, exactly there; it is named nowhere else.
	if d.Outcome() == decide.Allow && r.ConfirmationEventID != "" && !hashRe.MatchString(string(r.ConfirmationBindingEvidenceHash)) {
		return decide.Basis{}, "", false, fmt.Errorf("%w: an ALLOW after a confirmation names no well-formed evidence value of its binding", ErrRequest)
	}
	if (d.Outcome() == decide.Escalate || d.Outcome() == decide.Reject || d.Outcome() == decide.Clarify) && !d.HasCompleteBasis() {
		return w.checkEarly(r)
	}
	if !d.HasCompleteBasis() {
		return decide.Basis{}, "", false, ErrNoEvaluatedBasis
	}
	if r.TurnID != "" || r.TurnPrincipalID != "" {
		return decide.Basis{}, "", false, fmt.Errorf("%w: only an early ESCALATE, REJECT or CLARIFY names a turn and a principal", ErrRequest)
	}
	if err := r.Evaluated.Check(d); err != nil {
		return decide.Basis{}, "", false, err
	}
	basis := d.Basis()
	if !snapshotRe.MatchString(basis.EvidenceSnapshotID) {
		return decide.Basis{}, "", false, fmt.Errorf("%w: the evidence snapshot ID does not match the contract", ErrRequest)
	}
	if !packVersionRe.MatchString(basis.PackVersion) {
		return decide.Basis{}, "", false, fmt.Errorf("%w: the pack version does not match the contract", ErrRequest)
	}
	for _, f := range basis.EvidenceFreshness {
		if !packRe.MatchString(f.Source) {
			return decide.Basis{}, "", false, fmt.Errorf("%w: an evidence source does not match the contract", ErrRequest)
		}
	}
	policy, ok := grants.BoundPolicy(basis, r.PolicyID)
	if !ok {
		return decide.Basis{}, "", false, fmt.Errorf("%w: no single policy is bound: name one policy the basis holds", ErrRequest)
	}
	if r.ConfirmationRequest != nil {
		if err := w.checkRequest(r, basis); err != nil {
			return decide.Basis{}, "", false, err
		}
	}
	return basis, policy, false, nil
}

// checkEarly is check for an early decision (A663, A581, A590, A795): an ESCALATE, REJECT or CLARIFY whose basis is incomplete. It needs the turn and the verified principal as its key, names no confirmation, no
// confirmation request and no disposition (it has no step and no grant), and its evaluated set must still be the one the decision holds (TRU-13). It binds no policy and holds no snapshot.
func (w *Writer) checkEarly(r Request) (decide.Basis, string, bool, error) {
	if !turnRe.MatchString(r.TurnID) || !principalRe.MatchString(r.TurnPrincipalID) {
		return decide.Basis{}, "", false, fmt.Errorf("%w: an early ESCALATE, REJECT or CLARIFY names the turn and the verified principal in their contract forms", ErrRequest)
	}
	if r.ConfirmationRequest != nil || r.ConfirmationEventID != "" || r.DispositionDecisionID != "" {
		return decide.Basis{}, "", false, fmt.Errorf("%w: an early ESCALATE, REJECT or CLARIFY names no confirmation and no disposition", ErrRequest)
	}
	if err := r.Evaluated.Check(r.Decision); err != nil {
		return decide.Basis{}, "", false, err
	}
	basis := r.Decision.Basis()
	if !packVersionRe.MatchString(basis.PackVersion) {
		return decide.Basis{}, "", false, fmt.Errorf("%w: the pack version does not match the contract", ErrRequest)
	}
	return basis, "", true, nil
}

// requireEscalationDisposition checks, before anything is written, that the disposition a decision names is an existing ESCALATE decision of the same tenant (REQ-TRU-010). A
// missing decision, another tenant's, one with another outcome and (A542) one of another intent or intent hash are one answer. The database's foreign key (migration 0012) says the first three behind it.
func requireEscalationDisposition(ctx context.Context, tx pgx.Tx, r Request, id string) error {
	var outcome, intentHash string
	var intentID *string
	err := tx.QueryRow(ctx, `SELECT outcome, intent_hash, json ->> 'intent_id' FROM decision_record WHERE tenant_id = $1 AND decision_id = $2`, r.TenantID, id).Scan(&outcome, &intentHash, &intentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDispositionNotValid
	}
	if err != nil {
		return fmt.Errorf("%sread the disposition: %w", errPrefix, err)
	}
	if outcome != string(decide.Escalate) {
		return ErrDispositionNotValid
	}
	// A542 (interim, relayed, not yet committed): a disposition belongs to the same intent as the action decision that names it, the same intent ID and the same intent hash. An ESCALATE of
	// the tenant for another intent, or for this intent with other content, is not this decision's disposition: the same typed answer as for one that does not exist.
	if intentID == nil || *intentID != r.IntentID || intentHash != string(r.IntentHash) {
		return ErrDispositionNotValid
	}
	return nil
}

func stamp(t time.Time) contracts.CommonV1Timestamp {
	return contracts.CommonV1Timestamp(t.UTC().Format(timeLayout))
}

func reasonStrings(d decide.Decision) []string {
	out := []string{}
	for _, c := range d.Reasons() {
		out = append(out, c.String())
	}
	return out
}

// recordVersion is the contract version of the record: 2.1 only for one that states the reason that minor added, so every other record is what it was (AGENT-15).
func recordVersion(d decide.Decision) string {
	for _, c := range d.Reasons() {
		if c.String() == decide.ReasonModeNotSet {
			return schemaVModes
		}
	}
	return schemaV
}

func reasonCodes(d decide.Decision) []contracts.DecisionRecordV2ReasonCodesItem {
	out := []contracts.DecisionRecordV2ReasonCodesItem{}
	for _, c := range d.Reasons() {
		out = append(out, contracts.DecisionRecordV2ReasonCodesItem(c.String()))
	}
	return out
}

func freshness(b decide.Basis) []contracts.DecisionRecordV2EvidenceFreshnessItem {
	out := []contracts.DecisionRecordV2EvidenceFreshnessItem{}
	for _, f := range b.EvidenceFreshness {
		out = append(out, contracts.DecisionRecordV2EvidenceFreshnessItem{Source: contracts.CommonV1PackId(f.Source), AgeSeconds: f.AgeSeconds,
			EffectiveLimitSeconds: contracts.CommonV1PositiveInt(f.EffectiveLimitSeconds), LimitSetBy: contracts.EnumsV1LimitSetBy(f.LimitSetBy)})
	}
	return out
}

type ruleVersion struct {
	RuleID   string `json:"rule_id"`
	PolicyID string `json:"policy_id"`
	Version  string `json:"version"`
}

func policyVersions(b decide.Basis) []ruleVersion {
	out := []ruleVersion{}
	for _, r := range b.PolicyRules {
		out = append(out, ruleVersion{r.RuleID, r.PolicyID, r.Version})
	}
	return out
}

// planMatches is A230: an ALLOW that follows a confirmation is written only when the confirmation was given for the very plan the steps carry. The hash must be well formed, there must
// be exactly one step (a confirmation approves one action, SoT 43.2a) and its plan hash must equal it. Anything else is refused before anything is written.
func planMatches(r Request) bool {
	if !hashRe.MatchString(string(r.ConfirmationPlanHash)) || len(r.Steps) != 1 {
		return false
	}
	for _, s := range r.Steps {
		if s.PlanHash != r.ConfirmationPlanHash {
			return false
		}
	}
	return true
}

// grantIssued is the payload of GRANT_ISSUED: the grant, its decision, its step and its expiry, and the confirmation event the grant follows when there is one.
func grantIssued(g issuedGrant, decisionID, confirmationEventID string) map[string]any {
	p := map[string]any{"grant_id": g.id, "decision_id": decisionID, "capability_id": g.capabilityID, "plan_step": g.planStep, "expires_at": g.expiresAt}
	if confirmationEventID != "" {
		p["confirmation_event_id"] = confirmationEventID
	}
	return p
}

// declinedByApprover reports whether the decision is a decline of the approver (the reason code DECLINED_BY_APPROVER, SoT 43.2a).
func declinedByApprover(d decide.Decision) bool {
	for _, c := range d.Reasons() {
		if c.String() == "DECLINED_BY_APPROVER" {
			return true
		}
	}
	return false
}

// refusalReason is the refusal_reason of CONFIRMATION_REFUSED: empty is the binding mismatch, the only reason before TRU-23 (A897).
func refusalReason(named string) string {
	if named == "" {
		return confirm.RefusalBindingMismatch
	}
	return named
}
