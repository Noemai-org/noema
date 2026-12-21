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
type Journal interface {
	Receive(ctx context.Context, r Received) (Receipt, error)
	Find(ctx context.Context, tenantID, principalID, agentID, proposalID string) (Receipt, error)
}

// Admitter turns a received proposal into a stored, admitted intent: the deterministic builder (no model), the gate's proposal rule and the intent store.
// It returns the intent reference (int_…@1), or a *Refusal for a proposal the builder or the gate refuses.
type Admitter interface {
	Admit(ctx context.Context, p contracts.ActionProposalV1, s understanding.AgentSession, r proposal.Ref) (string, error)
}

// View is what the proposal's run has reached, as the reply shows it: the progress, and for a decided proposal its decision id, outcome and internal codes
// (mapped to coarse classes here, never shown).
type View struct {
	Progress   contracts.ProposalReplyV1ProposalProgress
	DecisionID string
	Outcome    contracts.EnumsV4DecisionOutcome
	Codes      []string
}

// Runner runs an admitted proposal through the same path as a Mode 1 intent (evidence, Trust, Execution, verification) and reads its state.
type Runner interface {
	Run(ctx context.Context, s understanding.AgentSession, correlationID, proposalID, intentRef string) (View, error)
	State(ctx context.Context, s understanding.AgentSession, correlationID, proposalID string) (View, error)
}

// IDs mints the proposal id (prp_) and the intent id (int_).
type IDs interface {
	ID(prefix string) (string, error)
}

// Config is the gateway's composition. Every member is required; Enabled is the deployment's Mode 2 switch (A1499), and false refuses everything. Audit records
// the SECURITY_EVENT of a refusal after a valid agent session (BEN-39 P7b, A1510): the RecordJournal, under the same tenant logins.
type Config struct {
	Enabled    bool
	Audience   string
	Keys       Keys
	Signatures Signatures
	Journal    Journal
	Admit      Admitter
	Run        Runner
	IDs        IDs
	Now        func() time.Time
	Audit      SecurityEvents
}

// Gateway is the proposal path.
type Gateway struct {
	c Config
	v verifier
}

// New refuses a composition with a member missing.
func New(c Config) (*Gateway, error) {
	if c.Audience == "" || c.Keys == nil || c.Signatures == nil || c.Journal == nil || c.Admit == nil || c.Run == nil || c.IDs == nil || c.Now == nil || c.Audit == nil {
		return nil, errors.New("proposalgateway: every member of the configuration is required")
	}
	return &Gateway{c: c, v: verifier{audience: c.Audience, keys: c.Keys, sigs: c.Signatures, now: c.Now}}, nil
}

// Propose handles POST /v1/proposals. correlationID is the one the edge minted for this request; a deduplicated reply carries the original's.
func (g *Gateway) Propose(ctx context.Context, in Inbound, correlationID string) (contracts.ProposalReplyV1, *Refusal) {
	if !g.c.Enabled {
		return contracts.ProposalReplyV1{}, refusedModeOff
	}
	v, r, kind := g.v.verify(ctx, in, true)
	if r != nil { // after the session: the refusal is audited by its kind, and answered as it is (BEN-39 P7b)
		g.audit(ctx, in.Agent.Tenant, in.Agent.PrincipalType, in.Agent.ID, in.Agent.AgentID, correlationID, kind)
		return contracts.ProposalReplyV1{}, r
	}
	p := *v.Proposal
	rec, err := g.received(v, p, correlationID)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	got, err := g.c.Journal.Receive(ctx, rec)
	if err != nil {
		g.audit(ctx, in.Agent.Tenant, in.Agent.PrincipalType, in.Agent.ID, in.Agent.AgentID, correlationID, kindOfReceipt(err))
	}
	switch {
	case errors.Is(err, ErrConflict):
		return contracts.ProposalReplyV1{}, refusedRequest("IDEMPOTENCY_CONFLICT")
	case errors.Is(err, ErrInFlight):
		return contracts.ProposalReplyV1{}, refuse(http.StatusConflict, "PROPOSAL_IN_FLIGHT")
	case errors.Is(err, ErrReplayed):
		return contracts.ProposalReplyV1{}, refusedRequest("REQUEST_ID_REUSED")
	case errors.Is(err, ErrRateLimited): // case 33: retryable, and nothing was appended
		return contracts.ProposalReplyV1{}, refuse(http.StatusTooManyRequests, "REQUEST_RATE_LIMITED")
	case errors.Is(err, ErrThrottled): // case 32: the class of T11's RATE_LIMITED, so the throttle names no control of its own
		return contracts.ProposalReplyV1{}, refuse(http.StatusForbidden, "RATE_LIMITED")
	case err != nil:
		return contracts.ProposalReplyV1{}, undetermined("RECORD_INTEGRITY_FAILURE") // the Record could not take it: nothing proceeds (EC-E16)
	}
	if got.Deduplicated {
		view, err := g.c.Run.State(ctx, v.Session, got.CorrelationID, got.ProposalID)
		if err != nil {
			return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
		}
		return reply(got, view)
	}
	intentID, err := g.c.IDs.ID("int")
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	intentRef, err := g.c.Admit.Admit(ctx, p, v.Session, proposal.Ref{IntentID: intentID, CorrelationID: got.CorrelationID,
		CreatedAt: g.c.Now().UTC().Format(time.RFC3339), RawRef: got.EventID})
	var refused *Refusal
	if errors.As(err, &refused) {
		return contracts.ProposalReplyV1{}, refused
	}
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	view, err := g.c.Run.Run(ctx, v.Session, got.CorrelationID, got.ProposalID, intentRef)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	return reply(got, view)
}

// Status handles GET /v1/proposals/{proposal_id}: signed like every agent-route request (A1515 item 1), and readable only by the same agent, principal and
// tenant. correlationID is the one the edge minted for this request. A refusal after the session is audited by its kind, as Propose's are (A1510 item 2, A1683).
func (g *Gateway) Status(ctx context.Context, in Inbound, proposalID, correlationID string) (contracts.ProposalReplyV1, *Refusal) {
	if !g.c.Enabled {
		return contracts.ProposalReplyV1{}, refusedModeOff
	}
	v, r, kind := g.v.verify(ctx, in, false)
	if r != nil {
		g.audit(ctx, in.Agent.Tenant, in.Agent.PrincipalType, in.Agent.ID, in.Agent.AgentID, correlationID, kind)
		return contracts.ProposalReplyV1{}, r
	}
	if !proposalIDRe.MatchString(proposalID) {
		return contracts.ProposalReplyV1{}, notAvailable
	}
	got, err := g.c.Journal.Find(ctx, v.Session.TenantID, v.Session.PrincipalID, v.Session.AgentID, proposalID)
	if errors.Is(err, ErrNotFound) {
		return contracts.ProposalReplyV1{}, notAvailable
	}
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	view, err := g.c.Run.State(ctx, v.Session, got.CorrelationID, got.ProposalID)
	if err != nil {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	got.Deduplicated = false
	return reply(got, view)
}

var notAvailable = refuse(http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED")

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
		KeyListGeneration: contracts.CommonV3PositiveInt(v.KeyListGen), Assurance: contracts.EnumsV4AssuranceSESSION,
		AgentVerification: contracts.RecordEventV6ProposalReceivedPayloadAgentVerification{Facts: facts}}
	if p.StatedReasoning != nil { // kept as a hash only, as data (A1490 D4); never parsed, never given to a model or to Trust
		h := contracts.CommonV3Hash(crypto.Hash([]byte(*p.StatedReasoning)))
		pl.StatedReasoningSha256 = &h
	}
	return Received{TenantID: v.Session.TenantID, CorrelationID: correlationID, Actor: fmt.Sprintf("%s:%s", v.Session.PrincipalType, v.Session.PrincipalID),
		PrincipalID: v.Session.PrincipalID, At: g.c.Now().UTC(), Payload: pl}, nil
}
