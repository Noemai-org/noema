package intake

import (
	"context"
	"errors"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// ErrPlanInvalid is what a Planner returns for a request it cannot plan, or for a plan that fails its own validation (the registry, the shape rules, the hash).
// T14 turns it into UNKNOWN PLAN_INVALID. Any other Planner error is a dependency failure: UNKNOWN INTERNAL_ERROR.
var ErrPlanInvalid = errors.New("intake: the plan is invalid")

// ConfirmationStatus is what the confirmation store says about one request (T13). The zero value is not a status: it ends the evaluation in UNKNOWN.
type ConfirmationStatus int

// The four statuses. The values 1 to 3 are fixed; ConfirmationDeclined was added after them.
const (
	// ConfirmationNotRequired: the trust profile asks for no approver confirmation for this request.
	ConfirmationNotRequired ConfirmationStatus = iota + 1
	// ConfirmationPending: the profile asks for one and there is no valid resolved confirmation: none yet, or the one there is has expired, is not eligible, or its binding
	// changed. A decline is not Pending: it is ConfirmationDeclined.
	ConfirmationPending
	// ConfirmationGiven: the profile asks for one and a valid ACCEPT resolved to a fresh evaluation (confirm.Proceed, INV-25), whose event the Confirmation names.
	ConfirmationGiven
	// ConfirmationDeclined: the profile asks for one and the approver declined it. T13 ends the evaluation in REJECT DECLINED_BY_APPROVER, recorded with the declined request's ID
	// (A542, A557; SoT 43.2a step 4). A Declined answer with no well-formed RequestID, or one that carries a NewRequest, is not an answer: UNKNOWN, with no Record and no plan.
	ConfirmationDeclined
	// ConfirmationRefused: the profile asks for one and the approver ACCEPTED it, but what the ACCEPT was given for has changed since (the binding no longer matches, INV-25, A897). T13 ends the
	// evaluation in REJECT NOT_AUTHORIZED, recorded with the refused request's ID and a SECURITY_EVENT CONFIRMATION_REFUSED, and no grant exists. A Refused answer with no well-formed RequestID, or
	// one that carries a NewRequest, is not an answer: UNKNOWN, with no Record and no plan.
	ConfirmationRefused
)

// FactSet is a set of plan facts by name, as one comparable value.
type FactSet struct{ Facts map[string]string }

// ParamSet is the policy params of the winning PERMIT rule of each capability (capability ID to param name to value), as one comparable value.
type ParamSet struct{ ByCapability map[string]map[string]string }

// CapabilitySet is the capability IDs T14 names to the Planner, as one comparable value.
type CapabilitySet struct{ IDs []string }

// FreshBinding is the two values of the confirmation binding (confirm.BindingInput, SoT 43.2a) that only the fresh evaluation knows: the content digest of the evidence it
// read at T9 (the binding's evidence_set_hash, A435) and the policy it was decided under at T11. The adapter recomputes the binding of a Given answer from the other six values of the stored request and these two,
// so an ACCEPT given for other evidence or another policy never resolves to this evaluation (INV-25). An adapter must refuse (return an error for) a Given answer when
// either value is empty. Trust passes what it knows and fails nothing on an empty value in this version.
type FreshBinding struct {
	// ConfirmationBindingEvidenceHash is the evidence value of the binding, the CONTENT digest T9 kept (SnapshotEvidence.ConfirmationBindingEvidenceHash: A365, A435; the contract's field is still
	// named evidence_set_hash), in its Hash form; empty when the Evidence port did not give it. It is not the snapshot's set hash.
	ConfirmationBindingEvidenceHash string
	// PolicyVersion is the composite of EVERY policy version that took part in T11 (decide.CompositePolicyVersion, A341, A367): "sha256:" and the lower-case SHA-256 hex of the RFC 8785
	// form of the sorted, distinct JSON array of their "policy_id@version" strings, for one policy version as for many. Empty when none took part or one cannot be bound. It is the
	// policy_version of confirm.BindingInput, and the Writer binds the same value, so the two agree byte for byte.
	PolicyVersion string
	// OriginalMagnitude is the sealed original's magnitude T10 kept (GW1): the adapter that asks the Planner for the plan hash gives it the same fact T14 does, so the two plans are the same plan.
	OriginalMagnitude *PlanMagnitude
	// SealedFacts are the facts T10 kept from the sealed evidence (A1377): the plan hash is asked for with them, as T14 does, so the two plans are the same plan.
	// It is a pointer so a FreshBinding stays comparable; nil when T10 kept none.
	SealedFacts *FactSet
	// ConfirmRequired is set when the governed gate found the one write step above the pack's approval threshold (A1337, finality.Admit): a person confirms it although no policy rule asked for a
	// confirmation. The adapter then asks the pack for the terms of a governed approval (ConfirmationPath, GovernedConfirmationPolicy), and a pack that gives none ends the evaluation in UNKNOWN.
	ConfirmRequired bool
	// NoPolicyConfirm is set when T11 ran and the winning effect was a PERMIT: no policy rule asked for a confirmation of this intent (A1565). A capability that has a CONFIRM rule then needs none
	// when that rule's condition is false. Unset (T11 did not run, or a CONFIRM won) the adapter answers from the capability's terms as before.
	NoPolicyConfirm bool
	// PolicyParams are T11's policy params, which T14 gives the Planner (A363): the adapter that asks the Planner for the plan hash gives it the same, so the two plans are the same plan (A1565).
	// A pointer so a FreshBinding stays comparable; nil when T11 kept none.
	PolicyParams *ParamSet
	// Capabilities are the capability IDs T14 asks the Planner to plan (PlanRequest.Capabilities): a Planner with a runnable set refuses a request that names none, so the adapter names the same ones
	// (A1565). A pointer so a FreshBinding stays comparable; nil when T14 names none.
	Capabilities *CapabilitySet
}

// RequestSpec says how to create the confirmation request T13 asks for. Requirement is the approver requirement of the contract: SELF, MAKER_CHECKER or ROLE:<role> (the role in
// lower case, as enums.v1.json writes it); anything else is not a requirement. A TTL under one second is not a TTL (the expiry is in whole Unix seconds). TTL is the
// request's lifetime, taken from the pack or the configuration and never chosen in Trust (AGENT-16). The requester is not in the spec: Trust takes it from the admitted
// intent's PrincipalID, which comes only from the authenticated session (INV-12).
type RequestSpec struct {
	Requirement string
	TTL         time.Duration
	// Packet, when set, asks for the approval packet of the request (A1337): the pack's texts for the capability. Trust adds the one step's own figures and the writer builds the packet in the
	// request's transaction. Nil means a request with no packet.
	Packet *PacketTerms
}

// PacketTerms are the texts and facts the pack gives the approval packet of one governed capability. ExecutedParam is the grant parameter that holds the magnitude (A954).
type PacketTerms struct {
	Summary         string
	ReasonCode      string
	SlotStatus      string
	ConnectorTier   string
	RiskSignals     []string
	OnApprove       string
	OnDecline       string
	DerivationLabel string
	ExecutedParam   string
	// NonMonetary is set by the pack's terms only for a write whose pack-declared risk class is non-monetary and which declares no magnitude parameter (A1598). The packet then has no amount (version 3);
	// a plan step's own figure is never shown for it. Without it a step with no magnitude ends the evaluation in UNKNOWN (A1337).
	NonMonetary bool
}

// PacketSpec is PacketTerms with the figure of the one write step: the money it moves, in the unit the pack declares (a currency code) and integer minor units.
type PacketSpec struct {
	PacketTerms
	Currency    string
	AmountMinor int64
}

// Confirmation is the answer of Confirmations.Status. EventID names the confirmation event a Given answer rests on; the grant of the ALLOW follows it.
type Confirmation struct {
	Status   ConfirmationStatus
	EventID  string
	PlanHash string // a Given answer: the plan hash the confirmation was given for (A230); the intake compares it with the plan T14 builds and the writer with the steps
	// RequestID is the confirmation request the answer rests on (a cfr_ ID). Pending: the open, unexpired request, if one exists. Given and Declined: the request that was
	// answered; a Given answer without one is not an answer. NotRequired carries none.
	RequestID string
	// NewRequest is set only on Pending. Non-nil means no open request exists and Trust must create one from the spec; nil with a RequestID means one is already open and no
	// second request is made. A Pending answer with both, or with neither, is not an answer (UNKNOWN).
	NewRequest *RequestSpec
	// RefusalReason is why a Refused answer was refused (TRU-23): empty means the binding changed (A897), confirm.RefusalApproverNotEligible means the authority of the approver or of the
	// initiating principal was not shown in force after the approval. Any other value on a Refused answer is not an answer (UNKNOWN); on any other status it is ignored by nobody: it is refused.
	RefusalReason string
}

// Confirmations answers T13. The adapter hides the confirmation store and applies trust/confirm (Resolve, BindingHash): the intake asks one question and takes one answer.
// f is what the fresh evaluation knows about the binding; the adapter adds the other six values from the stored request.
type Confirmations interface {
	Status(ctx context.Context, a AdmittedIntent, f FreshBinding) (Confirmation, error)
}

// PlanRequest is what Trust asks the Planner for. WriteRequired is what T3 learned: a read has no write step.
type PlanRequest struct {
	TenantID      string
	CorrelationID string
	IntentID      string
	IntentVersion int
	IntentHash    string
	IntentNode    string
	WriteRequired bool
	// Capabilities are the capability IDs to plan now (TRU-14). A first evaluation of a write names the authorized capabilities that are runnable when the service has a Runnable
	// port (A511), never an empty list; with no such port it is empty and the planner plans the action graph's first step(s) as before.
	// A continuation evaluation (EvaluateStep) names exactly the one capability whose step it decides; the planner plans that step and no other.
	Capabilities []string
	// PolicyParams are the parameters of the winning PERMIT rule of each capability, as T11 read them (capability ID to param name to value). The planner takes a graph
	// `policy_param` from here and from nowhere else (A363, interim, relayed, not yet committed).
	PolicyParams map[string]map[string]string
	// Facts are values the caller learned from verified results (for example case_id), for a graph `fact` param; set only by a continuation evaluation.
	Facts map[string]string
	// EvidencePacket is the evidence packet for a graph `evidence_packet` param; set only by a continuation evaluation.
	EvidencePacket string
	// Continuation is true only for a continuation evaluation (EvaluateStep, A1258): the steps before this one have run, so they are not in this plan. A first evaluation leaves it false, and
	// the planner then refuses a step whose dependency is not planned with it (PLN-03, REQ-AG-003).
	Continuation bool
}

// PlanStep is one step of a plan as plain values: the capability, the target and the hash of the parameters. Its index in Plan.Steps is its plan step number.
type PlanStep struct {
	CapabilityID string
	TargetRef    string
	ParamsHash   string
	// Magnitude is what the step moves, set by the Planner's adapter only for a capability whose descriptor names a magnitude parameter (GW1, A1320); nil for every other step.
	Magnitude *PlanMagnitude
}

// Plan is a plan as plain values. Hash is the plan hash ("sha256:" and 64 lower-case hex). A plan for a read has no step and still has its hash (ruling A205, Q3), so
// that the Decision Record always names a plan.
type Plan struct {
	Hash  string
	Steps []PlanStep
	// Path is how the pack's action graph admitted the steps (REQ-AG-003, A1956). The Planner's adapter sets it for every plan that has a step. It is not hashed and decides nothing:
	// it goes to the Record as PLAN_CREATED.
	Path *PlanPath
}

// PlanPath is the graph a plan is a path of, the node of each step in step order, and the declared edges that admitted the steps.
type PlanPath struct {
	GraphID      string // optional: the pack's id of the graph
	GraphVersion string
	IntentNode   string
	Nodes        []string
	Edges        []PlanEdge
}

// PlanEdge is one declared edge that admitted a step: the step's own node depends on DependsOn. A step that is a declared root has none.
type PlanEdge struct {
	Step      int
	DependsOn string
	Node      string
}

// Planner answers T14. The adapter calls execution/planner and returns ErrPlanInvalid when the plan cannot be built or hashed; Trust imports no execution package.
type Planner interface {
	Plan(ctx context.Context, r PlanRequest) (Plan, error)
}

// RecordStep is one write plan step to issue a grant for.
type RecordStep struct {
	PlanStep     int64
	CapabilityID string
	TargetRef    string
	ParamsHash   string
}

// NewClarification is the caller's part of a clarification (clarification.v1), as the Recorder's Writer takes it (recorder.NewClarification).
type NewClarification struct {
	Slot                string
	CandidateSetID      string // cns_..., for OPTIONS and ATTRIBUTE; empty for SLOT
	CandidateSetVersion int64
	ExpiresAt           int64 // Unix seconds, on the Writer's clock
	Round               int
}

// RecordRequest is what T15 hands to the Recorder, in the intake's own types. Decision is the ALLOW candidate with the basis of the builder in Evaluated, which the
// adapter passes to recorder.Request unchanged (TRU-13); BasisDigest is that builder's digest, for the adapter to compare.
type RecordRequest struct {
	// WriteNeeded is whether the request led to a write, as T3 asked the pack's rule (A2026); nil when the evaluation was decided before T3 asked. The Recorder writes it in DECISION_MADE and never in the
	// signed Decision Record.
	WriteNeeded         *bool
	TenantID            string
	CorrelationID       string
	PrincipalID         string
	IntentID            string
	IntentHash          string
	IntentVersion       int
	Decision            decide.Decision
	Evaluated           *decide.BasisBuilder
	BasisDigest         string
	PlanHash            string
	PlanPath            *PlanPath // the plan's path of the action graph (A1956), for the PLAN_CREATED event of an ALLOW with write steps; nil for every other decision
	Steps               []RecordStep
	ConfirmationEventID string // empty when no confirmation was required
	// ConfirmationPlanHash is the plan hash that confirmation was given for (A230), empty with no confirmation; the writer refuses an ALLOW whose steps carry another.
	ConfirmationPlanHash string
	// ConfirmationBindingEvidenceHash is the evidence component of the binding of the confirmation an ALLOW follows (A435): the content digest T9 kept, which the Recorder needs to
	// recompute the binding of that confirmation. It is NOT the grant's evidence_set_hash (the snapshot's set hash, which the adapter takes from the snapshot): the grant never carries
	// it. Empty for an ALLOW that follows no confirmation and for every other decision.
	ConfirmationBindingEvidenceHash string
	// Agent is the admitted intent's agent (BEN-39 P5b), set only on an ALLOW with steps: every grant of the decision is then issued as the agent's. nil for a person's intent and every other decision.
	Agent *AgentActor
	// DeclinedRequestID is the confirmation request (cfr_...) a REJECT DECLINED_BY_APPROVER rests on (A470, A542): required and well formed for that reject (the intake and the Recorder's
	// adapter refuse an empty or malformed one) and empty for every other decision. The Recorder's writer shape-checks it and refuses any other outcome that names one.
	DeclinedRequestID string
	// RefusedRequestID is the confirmation request (cfr_...) whose ACCEPT a REJECT refuses because its binding changed (A897): required and well formed for that reject, empty for every other
	// decision, and never together with DeclinedRequestID.
	RefusedRequestID string
	// RefusalReason is the reason the Record gives for that refusal (TRU-23): empty is the binding mismatch of A897; otherwise one of confirm.RefusalReasonKnown. Empty with no RefusedRequestID.
	RefusalReason string
	// DispositionDecisionID is the ESCALATE disposition (a decision with no step and no grant, recorded first through the Recorder) that an escalation action decision links (A503;
	// PERD 23.1, REQ-TRU-010); optional, and empty for every decision this intake records itself: the escalation path records the disposition and passes its ID. The Recorder's writer
	// keeps its rule that a disposition it is given is an existing same-tenant ESCALATE decision (ErrDispositionNotValid).
	DispositionDecisionID string
	// ConfirmationRequest is set only on a CONFIRM decision that creates the confirmation request (T13, Pending with a NewRequest): the eight bound values, the approver
	// requirement, the requester and the expiry. The Recorder mints the request ID and computes the binding hash itself (SoT 43.2a); a CONFIRM that names an already open
	// request carries none, and so does every other decision.
	ConfirmationRequest *NewConfirmationRequest
	// Clarification is set only on a CLARIFY decision (A563, A786, A795; interim, relayed): the slot it asks about, the candidate set an OPTIONS or ATTRIBUTE question offers, its expiry and its
	// round. The Recorder's adapter requires it for a CLARIFY and refuses it on any other outcome; the Writer mints the clr_ ID. recordClarify builds it (A803) when the Service has ClarificationFacts.
	Clarification *NewClarification
	// TurnID is the client's request ID of the turn the request answers (A581, A590; interim, relayed): set by the intake from Request.TurnID, and only on a decision recorded with an
	// incomplete basis, so that a replay of the same turn returns the stored decision and a new turn records a new one. A REJECT of a later step answers no turn and carries earlyKey's value
	// here, in the same form (A1955). Empty for every other decision.
	TurnID string
	// PlanInputs are what the plan of an ALLOW with write steps is recomputed from (A917, A1009): set by T15 for a decision that has steps, nil for every other.
	PlanInputs *RecordPlanInputs
	// Resolution and Reconciliation are what T7 and T10 made in this evaluation, for the CANDIDATES_RESOLVED and STATE_RECONCILED events the Recorder appends with the decision (A1290). Each is
	// nil when its step did not run in this evaluation: no event is written for a step that was not run.
	Resolution     *RecordResolution
	Reconciliation *RecordReconciliation
	// SLAEvaluations is what T12 made of each clock that applied, in the order of the clocks, for the SLA_EVALUATED events of the decision (TRU-06). Empty when no clock was evaluated.
	SLAEvaluations []clocks.Status
	// Freeze is the freeze row T10 asked for (RES-02, A794): set when it found a contradiction or a confirmed compensation of the intent's target, nil otherwise. The Recorder writes it with the
	// decision, unless a row of the same cause is already open.
	Freeze *reconcile.FreezeSet
	// Reservation is the room the decision takes in the exposure meter (GW1, A1320; REQ-TRU-014): set by T15 only for an ALLOW whose write step the finality table found eligible with room,
	// and always for that step, which is the one of ReservationStep. nil for every other decision.
	Reservation     *RecordReservation
	ReservationStep int
	// HandoffCapabilityID and HandoffStepOf are set only for an ESCALATE (EXE-18; REQ-TRU-010): the capability it is about, when the intent or the step names one, and the ESCALATE disposition whose step it was
	// reached on, when it was reached on one. The first picks the tenant's handoff setting; the second says that this ESCALATE is no handoff of its own.
	HandoffCapabilityID string
	HandoffStepOf       string
	HandoffMatter       HandoffMatter
}

// RecordResolution is the candidate ranking of T7: the candidate set the Candidates adapter named (empty: the Recorder mints one) and the ranking itself.
type RecordResolution struct {
	SetID      string
	Resolution candidaterank.Resolution
}

// RecordReconciliation is what T10 reconciled: the derived classification, the fact status of the sealed items and, when they name one source, that source.
type RecordReconciliation struct {
	Classification string
	FactStatus     string
	Source         string
}

// RecordPlanInputs are the inputs of the plan of an ALLOW decision: the capabilities the planner was asked to plan, the policy params of each, the facts a continuation learned (the evidence
// packet of a step is kept in them under EvidencePacketFact) and the SLA phase of the evaluation.
type RecordPlanInputs struct {
	Capabilities []string
	PolicyParams map[string]map[string]string
	Facts        map[string]string
	SLAPhase     string
}

// EvidencePacketFact is the key under which the evidence packet of a continuation step is kept among the stored facts: the plan of that step is recomputed from it.
const EvidencePacketFact = "evidence_packet_hash"

// The two facts Trust puts into every plan request from the admitted intent (A1303): the intent's id, and its stored logical resolution epoch as a decimal string. A graph `fact` param may name them
// (`created_by_intent`, `epoch` of a case create). They come from the admitted intent and from nowhere else, so a step's or a caller's fact of the same name is replaced.
const (
	IntentIDFact        = "intent_id"
	ResolutionEpochFact = "logical_resolution_epoch"
)

// NewConfirmationRequest is a confirmation request to create, as plain values. The first eight are the binding of SoT 43.2a (confirm.BindingInput); the intake does not import
// trust/confirm, so it names them here and the Recorder checks them and computes the hash. Requirement is the contract's approver requirement (SELF, MAKER_CHECKER or
// ROLE:<role>), RequesterID the admitted intent's principal (INV-12) and ExpiresAt the expiry in Unix seconds, from the evaluation's one clock reading and the spec's TTL.
type NewConfirmationRequest struct {
	PrincipalID                     string
	IntentHash                      string
	CapabilityID                    string
	TargetRef                       string
	ParamsHash                      string
	ConfirmationBindingEvidenceHash string
	PlanHash                        string
	PolicyVersion                   string
	Requirement                     string
	RequesterID                     string
	ExpiresAt                       int64
	// Packet is set when the request asked for an approval packet (A1337): the Recorder builds it in the request's own transaction and binds its hash.
	Packet *PacketSpec
}

// RecordResult is what was written: the decision ID, the IDs of the grants issued, one per step in step order, and, when the request created a confirmation request, its ID.
type RecordResult struct {
	DecisionID string
	GrantIDs   []string
	// Shadow is the Recorder's answer that the capability is in SHADOW (A2026; SoT v1.18 §39): the decision is recorded as the one Trust would have made, with no grant for its write step and, for a
	// CONFIRM, no request. Only the Recorder says so; nothing the intake holds can.
	Shadow bool
	// ConfirmationRequestID is the cfr_ ID the Recorder minted for the ConfirmationRequest of the RecordRequest; empty when none was asked for or none was created (a stored
	// decision of the same input was returned instead).
	ConfirmationRequestID string
}

// Recorder answers T15. The composition implements Record with recorder.Writer inside one transaction it owns and commits, so the intake never touches the database
// and the Decision Record, the grants and their events appear together or not at all (PERD 32.4, EC-E16). A returned error means nothing was written.
//
// The port is documented for every outcome (A456, A470): the decision ID comes back for every recorded outcome. A plan hash and steps are required only for ALLOW; a non-ALLOW with no
// steps and no plan hash is recorded as it is, and a grant on a non-ALLOW is refused before any transaction. A REJECT, CONFIRM or UNKNOWN never carries a grant. A REJECT DECLINED_BY_APPROVER
// must name the declined request in DeclinedRequestID (a cfr_ ID); every other decision carries none (A542, A597).
type Recorder interface {
	Record(ctx context.Context, r RecordRequest) (RecordResult, error)
}

// DispatchKey names one logical write for the dispatch budget: the same four values the ledger counts a key's dispatches by (ruling A153).
type DispatchKey struct {
	TenantID      string
	CorrelationID string
	CapabilityID  string
	TargetRef     string
}

// DispatchCount is how many times the key has been dispatched and how many it may be. The limit belongs to the ledger (ruling A153); the intake holds no number.
type DispatchCount struct {
	Used  int
	Limit int
	// PostconditionUnverified is whether the Record holds, for a dispatch of the key, a verdict whose reason is POSTCONDITION_UNVERIFIED: the target acknowledged the write and shows no
	// effect (PERD 29.1). The key is then never dispatched again, whatever is left of the budget (PERD 30.2, A1549 D-2).
	PostconditionUnverified bool
}

// Dispatches answers the question after T14: has this plan step used its dispatch budget. The adapter reads the Record's dispatch events through the ledger; the intake
// compares the two numbers and nothing else (A224: Trust itself decides ESCALATE, the runner's refusal is only the backstop).
type Dispatches interface {
	Count(ctx context.Context, k DispatchKey) (DispatchCount, error)
}
