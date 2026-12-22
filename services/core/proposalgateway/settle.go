package proposalgateway

// BEN-39 P6, A1679 on noema#1588 (SR B1; A1518; A1490 D3 and its fifth amendment; EC-E16): a refusal after a valid agent session is in the Record before it is
// answered, and a signature that was refused is answered with its recorded refusal and never evaluated again.

import (
	"context"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// settle decides what a request verify refused is answered with, the Record first. A signature the Record already holds a refusal for is answered with that
// refusal, whatever the list says now. Otherwise a body outside the contract is the gate's refusal (INTENT_REJECTED_AT_GATE, SHAPE), any other refusal after
// the session is a SECURITY_EVENT of its kind (A1510 item 2), and a request whose Authorization header fails is refused unrecorded (it has no session). A Record that cannot take the event makes the answer UNDETERMINED, never a refusal the Record does not hold. nil means the request
// verified and its signature was never refused.
func (g *Gateway) settle(ctx context.Context, in Inbound, v Verified, f *failure, correlationID string) *Refusal {
	if v.SignatureSHA256 != "" {
		code, found, err := g.c.Journal.RefusedSignature(ctx, in.Agent.Tenant, v.SignatureSHA256)
		if err != nil {
			return undetermined("RECORD_INTEGRITY_FAILURE")
		}
		if found {
			return answerFor(code)
		}
	}
	switch {
	case f == nil:
		return nil
	case f.shape:
		if err := g.c.Admit.Reject(ctx, v.Session, correlationID, []understanding.Reason{understanding.ReasonShape}); err != nil {
			return undetermined("RECORD_INTEGRITY_FAILURE")
		}
		return f.r
	case f.kind == "":
		return f.r
	}
	if err := g.c.Journal.Security(ctx, securityOf(in, v, correlationID, f.kind, f.recorded())); err != nil {
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return f.r
}

// underRate is the agent's rate (A1725, case 33), checked first: before settle reads or appends anything, so every request of the agent that reaches settle
// after a valid agent session is under it, a body that fails the contract included. At the limit the answer is REQUEST_RATE_LIMITED (TRY_LATER, 429) and
// nothing is appended (A1510); below it the request goes on and its recorded refusal, if any, stands. A request whose Authorization header fails has no
// session: it is refused unrecorded by settle, as before, and the rate is not asked. A Record that cannot answer is UNDETERMINED.
func (g *Gateway) underRate(ctx context.Context, in Inbound, f *failure) *Refusal {
	if f != nil && f.kind == "" && !f.shape {
		return nil
	}
	actor := chain.StoredKind(in.Agent.PrincipalType) + ":" + in.Agent.ID
	err := g.c.Journal.AgentRate(ctx, in.Agent.Tenant, in.Agent.AgentID, actor, g.c.Now().UTC())
	switch {
	case errors.Is(err, ErrRateLimited):
		return refuse(http.StatusTooManyRequests, "REQUEST_RATE_LIMITED")
	case err != nil:
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return nil
}

// recordedRefusal records r as a SECURITY_EVENT of kind on the request's signature, then answers it; UNDETERMINED if the Record cannot take it.
func (g *Gateway) recordedRefusal(ctx context.Context, in Inbound, v Verified, correlationID, kind string, r *Refusal) *Refusal {
	if err := g.c.Journal.Security(ctx, securityOf(in, v, correlationID, kind, r.Code)); err != nil {
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return r
}

// securityOf is the SECURITY_EVENT of one refusal: the token's tenant, principal and agent (the session the edge verified), the signature's hash and the code.
func securityOf(in Inbound, v Verified, correlationID, kind, code string) SecurityEvent {
	return SecurityEvent{TenantID: in.Agent.Tenant, CorrelationID: correlationID, PrincipalKind: in.Agent.PrincipalType, PrincipalID: in.Agent.ID, Kind: kind,
		AgentID: in.Agent.AgentID, SignatureSHA256: v.SignatureSHA256, Code: code}
}

// answerFor is the refusal a recorded code is answered with again. A code this path never records is UNDETERMINED (fail closed).
func answerFor(code string) *Refusal {
	switch code {
	case refusedCredentials.Code:
		return refusedCredentials
	case codeOutOfScope:
		return refusedScope
	case notAvailable.Code:
		return notAvailable
	case "IDEMPOTENCY_CONFLICT", "REQUEST_ID_REUSED":
		return refusedRequest(code)
	}
	return undetermined("INTERNAL_ERROR")
}

// gateRefusal is the refusal of a proposal the gate refused, from its recorded reason codes, as Admit answered it first.
func gateRefusal(reasons []string) *Refusal {
	if len(reasons) == 1 && reasons[0] == string(understanding.ReasonModeNotEnabled) {
		return refusedRequest("MODE_NOT_ENABLED")
	}
	return refusedRequest("INTENT_INVALID")
}

// holdKey is the key of the hold over one proposal's receipt and admission: the layer-1 key (D7), the tenant, the represented principal, the agent and the
// request_id.
func holdKey(s understanding.AgentSession, requestID string) string {
	return s.TenantID + "|" + s.PrincipalID + "|" + s.AgentID + "|" + requestID
}
