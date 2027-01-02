package proposalgateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// Received is what PROPOSAL_RECEIVED records, and the key layer 1 of the deduplication reads by (D7): the tenant, the represented principal, the agent
// and the request_id. The actor of the event is the principal (record-event.v6); the agent rides in the payload.
type Received struct {
	TenantID      string
	CorrelationID string
	Actor         string // <kind>:<usr_…>, the represented principal
	PrincipalID   string
	// At is the gateway's time of the receipt (the clock interface, INV-21): the agent-edge limits count their windows back from it (BEN-39 P7).
	At      time.Time
	Payload contracts.RecordEventV6ProposalReceivedPayload
}

// Receipt is the Journal's answer: the proposal the request belongs to and its PROPOSAL_RECEIVED event. Deduplicated is true when the request repeats an
// earlier one with the same key and the same body; the proposal, the correlation and the event are then the original's.
type Receipt struct {
	ProposalID    string
	CorrelationID string
	EventID       string
	Deduplicated  bool
	// DelegationRef is the delegation the proposal was received under. Its handle lives as long as that delegation (A1490 (h), D8; A1679): a read or a repeat
	// under any other delegation reads as an unknown handle.
	DelegationRef string
}

// SecurityEvent is one refusal after a valid agent session (A1679; A1518; A1510 item 2; A1490 D3, fifth amendment): SECURITY_EVENT, written by the edge
// before the refusal is answered. It holds ids, the hash of the signature bytes and the internal code; never a token, a key or a body (AGENT-13). The actor is
// the represented principal (PrincipalKind in the core's vocabulary, PrincipalID); the agent is the object.
type SecurityEvent struct {
	TenantID        string
	CorrelationID   string
	PrincipalKind   string
	PrincipalID     string
	AgentID         string
	Kind            string // a SecurityKind of record-event.v6
	SignatureSHA256 string // "" when the signature header could not be read
	Code            string // the internal refusal code (errors.v5), the one a replay of the signature is answered with
	// At is the gateway's time of the refusal (the clock interface, INV-21): the per-agent window of SECURITY_EVENTs counts back from it (BEN-39 P7b).
	At time.Time
}

// Progress is what the Record holds of a received proposal's admission: the admitted intent's reference, or the gate's recorded refusal codes, or neither
// (the receipt committed and nothing followed: a stuck RECEIVED, A1679).
type Progress struct {
	IntentRef string
	Rejected  []string
}

// The Journal's refusals.
var (
	ErrConflict = errors.New("proposalgateway: the request_id was used for another body")         // IDEMPOTENCY_CONFLICT
	ErrInFlight = errors.New("proposalgateway: an identical proposal is being admitted now")      // PROPOSAL_IN_FLIGHT, retryable
	ErrReplayed = errors.New("proposalgateway: the signature was already accepted for a request") // PROPOSAL_REPLAYED
	ErrNotFound = errors.New("proposalgateway: no such proposal for this agent")                  // NOT_FOUND_OR_NOT_AUTHORIZED
)

// Journal is the Record side of the gateway (Record first, EC-E16). Receive, in one transaction, refuses a signature already accepted, reads layer 1
// by the key, and either appends PROPOSAL_DEDUPLICATED for a repeat of the same body or appends PROPOSAL_RECEIVED for a new proposal. Nothing is done
// with a proposal whose event did not commit. Find reads a proposal's received event for exactly this tenant, principal and agent; any other is
// ErrNotFound, the same answer as no proposal.
//
// Security records a refusal after a valid agent session; RefusedSignature answers the code a signature was refused with, if it was (A1518: a refused
// proposal is never evaluated again by replaying it). Progress reads a received proposal's admission. Hold takes the per-key hold that spans a proposal's
// receipt and its admission, so a retry can resume a stuck receipt and two cannot both admit it; it is ErrInFlight when another request holds the key.
// SecurityLimited reads whether the agent's signed class of SECURITY_EVENTs in the window counted back from at has reached its limit (BO2 merge decision 4).
// Receive is made under the hold only (Held.Receive).
type Journal interface {
	Find(ctx context.Context, tenantID, principalID, agentID, proposalID string) (Receipt, error)
	Security(ctx context.Context, e SecurityEvent) error
	RefusedSignature(ctx context.Context, tenantID, signatureSHA256 string) (string, bool, error)
	Progress(ctx context.Context, tenantID, correlationID string) (Progress, error)
	Hold(ctx context.Context, tenantID, key string) (Held, error)
	SecurityLimited(ctx context.Context, tenantID, agentID string, at time.Time) (bool, error)
	// AgentRate is the agent's rate (A1725, case 33), asked first after a valid agent session: ErrRateLimited when what the agent's requests appended in the
	// window (its receipts and repeats, the gate's refusals of its bodies, its signed refusals) has reached the limit. actor is the represented principal in the
	// stored kind the gate's refusal is written with (chain.StoredKind). An error is never "below the limit".
	AgentRate(ctx context.Context, tenantID, agentID, actor string, at time.Time) error
}

// Held is one request's hold over its key (A1679). The Record writes made while it is held, the receipt and a refusal recorded under it, go through it: on
// the Record, on the hold's own connection, so a held request never waits for a second connection of the pool its hold already draws on (A1727). Release
// ends the hold; it is idempotent.
type Held interface {
	Receive(ctx context.Context, r Received) (Receipt, error)
	Security(ctx context.Context, e SecurityEvent) error
	Release()
}

// securityWriter is where a refusal's SECURITY_EVENT is written: the Journal, or the request's Held while it holds its key.
type securityWriter interface {
	Security(ctx context.Context, e SecurityEvent) error
}

// Admitter turns a received proposal into a stored, admitted intent: the deterministic builder (no model), the gate's proposal rule and the intent store.
// It returns the intent reference (int_…@1), or a *Refusal for a proposal the builder or the gate refuses.
// Reject records the gate's refusal of a body that fails the contract after its signature verified (INTENT_REJECTED_AT_GATE, codes only).
type Admitter interface {
	Admit(ctx context.Context, p contracts.ActionProposalV1, s understanding.AgentSession, r proposal.Ref) (string, error)
	Reject(ctx context.Context, s understanding.AgentSession, correlationID string, reasons []understanding.Reason) error
}

// View is what the proposal's run has reached, as the reply shows it: the progress, and for a decided proposal its decision id, outcome and internal codes
// (mapped to coarse classes here, never shown).
type View struct {
	Progress   contracts.ProposalReplyV1ProposalProgress
	DecisionID string
	Outcome    contracts.EnumsV4DecisionOutcome
	Codes      []string
}

// RunRequest names one admitted proposal's run. ProposalReceivedRef and RequestID are what the orchestrator confirms against the Record before it starts
// (the PROPOSAL_RECEIVED event of this tenant, principal, correlation and request); IntentRef is the stored, admitted intent (int_…@1).
type RunRequest struct {
	CorrelationID       string
	ProposalID          string
	ProposalReceivedRef string
	RequestID           string
	IntentRef           string
}

// Runner runs an admitted proposal through the same path as a Mode 1 intent (evidence, Trust, Execution, verification) and reads its state.
type Runner interface {
	Run(ctx context.Context, s understanding.AgentSession, q RunRequest) (View, error)
	State(ctx context.Context, s understanding.AgentSession, correlationID, proposalID string) (View, error)
}

// IDs mints the proposal id (prp_) and the intent id (int_).
type IDs interface {
	ID(prefix string) (string, error)
}

// Config is the gateway's composition. Every member is required; Enabled is the deployment's Mode 2 switch (A1499), and false refuses everything. The Journal
// also records the SECURITY_EVENT of a refusal after a valid agent session (A1679, A1510; BEN-39 P7b's limit is inside it).
type Config struct {
	Enabled    bool
	Audience   string
	Keys       Keys
	Signatures Signatures
	// Requests is the RFC 9421 check of a proposal (release 2). A status read stays on Signatures until the follow verb replaces it (A2064; the PR's CONFLICT block).
	Requests RequestSignatures
	Journal  Journal
	Admit    Admitter
	Run      Runner
	IDs      IDs
	Now      func() time.Time
	// Reads are the status read's token buckets (ING-24, R27). Required for a status read: without them every status read is refused (fail closed, AGENT-16).
	Reads *ReadLimiter
}

// Gateway is the proposal path.
type Gateway struct {
	c Config
	v verifier
}

// New refuses a composition with a member missing.
func New(c Config) (*Gateway, error) {
	if c.Audience == "" || c.Keys == nil || c.Signatures == nil || c.Requests == nil || c.Journal == nil || c.Admit == nil || c.Run == nil || c.IDs == nil || c.Now == nil {
		return nil, errors.New("proposalgateway: every member of the configuration is required")
	}
	return &Gateway{c: c, v: verifier{audience: c.Audience, keys: c.Keys, sigs: c.Signatures, requests: c.Requests, now: c.Now}}, nil
}

// Propose handles POST /v1/proposals. correlationID is the one the edge minted for this request; a deduplicated reply carries the original's.
// Every refusal after a valid agent session is in the Record before it is answered (settle, A1679, A1518). The receipt and the admission run under one
// hold of the request's key, so a retry of a receipt that committed with nothing after it resumes it, and no second request can admit it too (A1679, SR B3).
func (g *Gateway) Propose(ctx context.Context, in Inbound, correlationID string) (contracts.ProposalReplyV1, *Refusal) {
	if !g.c.Enabled {
		return contracts.ProposalReplyV1{}, refusedModeOff
	}
	v, f := g.v.verify(ctx, in, true)
	if r := g.underRate(ctx, in, f); r != nil {
		return contracts.ProposalReplyV1{}, r
	}
	if r := g.settle(ctx, in, v, f, correlationID); r != nil {
		return contracts.ProposalReplyV1{}, r
	}
	p := *v.Proposal
	held, err := g.c.Journal.Hold(ctx, v.Session.TenantID, holdKey(v.Session, string(p.RequestId)))
	if errors.Is(err, ErrInFlight) {
		return contracts.ProposalReplyV1{}, g.inFlight(ctx, g.c.Journal, in, correlationID)
	}
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("RECORD_INTEGRITY_FAILURE")
	}
	defer held.Release()
	rec, err := g.received(v, p, correlationID)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	got, err := held.Receive(ctx, rec)
	switch {
	case errors.Is(err, ErrConflict):
		return contracts.ProposalReplyV1{}, g.recordedRefusal(ctx, held, in, v, correlationID, kindRequestIDReused, refusedRequest("IDEMPOTENCY_CONFLICT"), "")
	case errors.Is(err, ErrInFlight):
		return contracts.ProposalReplyV1{}, g.inFlight(ctx, held, in, correlationID)
	case errors.Is(err, ErrReplayed):
		return contracts.ProposalReplyV1{}, g.recordedRefusal(ctx, held, in, v, correlationID, kindProposalReplayed, refusedRequest("REQUEST_ID_REUSED"), "")
	case errors.Is(err, ErrRateLimited): // case 33: retryable, and nothing was appended
		return contracts.ProposalReplyV1{}, refusedAgentRate
	case errors.Is(err, ErrThrottled): // case 32: the class of T11's RATE_LIMITED, so the throttle names no control of its own
		return contracts.ProposalReplyV1{}, refuse(http.StatusForbidden, "RATE_LIMITED")
	case err != nil:
		return contracts.ProposalReplyV1{}, undetermined("RECORD_INTEGRITY_FAILURE") // the Record could not take it: nothing proceeds (EC-E16)
	}
	if got.Deduplicated && got.DelegationRef != v.Session.DelegationRef {
		// The proposal's handle lived as long as the delegation it was received under (A1490 (h), D8): under another it is an unknown handle.
		return contracts.ProposalReplyV1{}, g.recordedRefusal(ctx, held, in, v, correlationID, kindCrossScope, notAvailable, "")
	}
	return g.advance(ctx, v, p, got)
}

// advance takes a received proposal as far as the Record says it has not yet gone: a new or stuck receipt is admitted and run; an admitted intent whose run
// never started is run; a recorded gate refusal is answered again; anything further is read. Nothing is admitted twice: the intent store and the run are
// reached only while the hold is held, and only when the Record holds no admission of the proposal.
func (g *Gateway) advance(ctx context.Context, v Verified, p contracts.ActionProposalV1, got Receipt) (contracts.ProposalReplyV1, *Refusal) {
	var prog Progress
	if got.Deduplicated {
		var err error
		if prog, err = g.c.Journal.Progress(ctx, v.Session.TenantID, got.CorrelationID); err != nil {
			return contracts.ProposalReplyV1{}, undetermined("RECORD_INTEGRITY_FAILURE")
		}
		if len(prog.Rejected) > 0 {
			return contracts.ProposalReplyV1{}, gateRefusal(prog.Rejected)
		}
		if prog.IntentRef != "" {
			view, err := g.c.Run.State(ctx, v.Session, got.CorrelationID, got.ProposalID)
			if err != nil {
				return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
			}
			if view.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED {
				return reply(got, view)
			}
		}
	}
	intentRef := prog.IntentRef
	if intentRef == "" {
		intentID, err := g.c.IDs.ID("int")
		if err != nil {
			return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
		}
		intentRef, err = g.c.Admit.Admit(ctx, p, v.Session, proposal.Ref{IntentID: intentID, CorrelationID: got.CorrelationID,
			CreatedAt: g.c.Now().UTC().Format(time.RFC3339), RawRef: got.EventID})
		var refused *Refusal
		if errors.As(err, &refused) {
			return contracts.ProposalReplyV1{}, refused
		}
		if err != nil {
			return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
		}
	}
	view, err := g.c.Run.Run(ctx, v.Session, RunRequest{CorrelationID: got.CorrelationID, ProposalID: got.ProposalID, ProposalReceivedRef: got.EventID,
		RequestID: string(p.RequestId), IntentRef: intentRef})
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	return reply(got, view)
}

// Status handles GET /v1/proposals/{proposal_id}: signed like every agent-route request (A1515 item 1), and readable only by the same agent, principal and
// tenant, under the delegation the proposal was received under (its handle expires with it, A1490 (h), A1679). Any other handle is recorded
// (CROSS_SCOPE_ATTEMPT, case 31) and reads as an unknown one. correlationID is the one the edge minted for this request: every refusal after the session is
// recorded on it, as Propose's are (A1510 item 2, A1683).
func (g *Gateway) Status(ctx context.Context, in Inbound, proposalID, correlationID string) (contracts.ProposalReplyV1, *Refusal) {
	if !g.c.Enabled {
		return contracts.ProposalReplyV1{}, refusedModeOff
	}
	v, f := g.v.verify(ctx, in, false)
	if r := g.underRate(ctx, in, f); r != nil {
		return contracts.ProposalReplyV1{}, r
	}
	if r := g.settle(ctx, in, v, f, correlationID); r != nil {
		return contracts.ProposalReplyV1{}, r
	}
	if r := g.readAllowed(v); r != nil {
		return contracts.ProposalReplyV1{}, r
	}
	if !proposalIDRe.MatchString(proposalID) {
		return contracts.ProposalReplyV1{}, g.recordedRefusal(ctx, g.c.Journal, in, v, correlationID, kindCrossScope, notAvailable, "")
	}
	got, err := g.c.Journal.Find(ctx, v.Session.TenantID, v.Session.PrincipalID, v.Session.AgentID, proposalID)
	if errors.Is(err, ErrNotFound) || (err == nil && got.DelegationRef != v.Session.DelegationRef) {
		return contracts.ProposalReplyV1{}, g.recordedRefusal(ctx, g.c.Journal, in, v, correlationID, kindCrossScope, notAvailable, "")
	}
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	prog, err := g.c.Journal.Progress(ctx, v.Session.TenantID, got.CorrelationID)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("RECORD_INTEGRITY_FAILURE")
	}
	if len(prog.Rejected) > 0 {
		return contracts.ProposalReplyV1{}, gateRefusal(prog.Rejected)
	}
	view, err := g.c.Run.State(ctx, v.Session, got.CorrelationID, got.ProposalID)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	got.Deduplicated = false
	return reply(got, view)
}

// readRateLimited is the words of a status read over its limit: the read was refused before any state was read, so the action is as it was (R27).
const readRateLimited = "The read was rate-limited. The action's state is unchanged."

// readAllowed spends one token of the session's, the agent's and the tenant's bucket. Without a limiter the read is refused (fail closed); over a bucket it is a 429 with
// Retry-After, answered before the Journal or the Runner is read.
func (g *Gateway) readAllowed(v Verified) *Refusal {
	if g.c.Reads == nil {
		return undetermined("INTERNAL_ERROR")
	}
	ok, wait := g.c.Reads.Allow(v.Session.TenantID, v.Session.AgentID, v.Session.AuthnRef, 1)
	if ok {
		return nil
	}
	r := refuse(http.StatusTooManyRequests, "REQUEST_RATE_LIMITED")
	r.Class, r.Message, r.RetryAfter = contracts.ErrorsV5AgentReasonClassTRYLATER, readRateLimited, wait
	return r
}

var notAvailable = refuse(http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED")

// refusedAgentRate is the agent's rate (case 33, retryable): a proposal over the agent's rate, and a request the agent's key signed while its signed class of
// SECURITY_EVENTs is over its limit (BO2 merge decision 4).
var refusedAgentRate = refuse(http.StatusTooManyRequests, "REQUEST_RATE_LIMITED")

func undetermined(code string) *Refusal {
	return refuse(http.StatusServiceUnavailable, code)
}

// received builds the PROPOSAL_RECEIVED of a verified proposal. It records hashes and ids only: no key, token, signature bytes or stated reasoning.
func (g *Gateway) received(v Verified, p contracts.ActionProposalV1, correlationID string) (Received, error) {
	proposalID, err := g.c.IDs.ID("prp")
	if err != nil {
		return Received{}, err
	}
	body, err := crypto.HashOf(p) // the RFC 8785 form: the same proposal in another member order is the same body (layer 1)
	if err != nil {
		return Received{}, err
	}
	params, err := crypto.HashOf(p.Params)
	if err != nil {
		return Received{}, err
	}
	facts := make([]contracts.EnumsV4AgentVerificationFact, len(v.Session.Facts))
	copy(facts, v.Session.Facts)
	pl := contracts.RecordEventV6ProposalReceivedPayload{ProposalId: contracts.CommonV3ProposalId(proposalID), RequestId: p.RequestId,
		AgentId: contracts.CommonV3AgentId(v.Session.AgentID), Kid: contracts.CommonV3AgentKeyId(v.Kid), DelegationRef: contracts.CommonV3DelegationId(v.Session.DelegationRef),
		CapabilityId: p.CapabilityId, TargetRef: p.TargetRef, BodySha256: contracts.CommonV3Hash(body), ParamsSha256: contracts.CommonV3Hash(params),
		SignatureSha256: contracts.CommonV3Hash(v.SignatureSHA256), KeyListDigest: contracts.CommonV3Hash(v.KeyListDigest),
		KeyListGeneration: contracts.CommonV3PositiveInt(v.KeyListGen), Assurance: string(contracts.EnumsV4AssuranceSESSION),
		AgentVerification: contracts.RecordEventV6ProposalReceivedPayloadAgentVerification{Facts: facts}}
	if p.StatedReasoning != nil { // kept as a hash only, as data (A1490 D4); never parsed, never given to a model or to Trust
		h := contracts.CommonV3Hash(crypto.Hash([]byte(*p.StatedReasoning)))
		pl.StatedReasoningSha256 = &h
	}
	return Received{TenantID: v.Session.TenantID, CorrelationID: correlationID, Actor: fmt.Sprintf("%s:%s", v.Session.PrincipalType, v.Session.PrincipalID),
		PrincipalID: v.Session.PrincipalID, At: g.c.Now().UTC(), Payload: pl}, nil
}
