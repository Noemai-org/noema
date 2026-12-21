package proposalgateway

// BEN-39 P6, A1679 on noema#1588 (SR B1; A1518; A1490 D3 and its fifth amendment; EC-E16): a refusal after a valid agent session is in the Record before it is
// answered, and a signature that was refused is answered with its recorded refusal and never evaluated again.

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/understanding"
)

// settle decides what a request verify refused is answered with, the Record first. A signature the Record already holds a refusal for is answered with that
// refusal, whatever the list says now. Otherwise a body outside the contract is the gate's refusal (INTENT_REJECTED_AT_GATE, SHAPE), and a body that names an
// identity is also a PRINCIPAL_OVERRIDE_ATTEMPT (A1497 item 1, A1683); any other refusal after the session is a SECURITY_EVENT of its kind (A1510 item 2); a
// request whose Authorization header fails is refused unrecorded (it has no session). A Record that cannot take the event makes the answer UNDETERMINED, never a
// refusal the Record does not hold (A1679; A1518 + AGENTS §3b, BO2 merge decision 1). nil means the request verified and its signature was never refused.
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
	}
	if f.kind == "" {
		return f.r
	}
	return g.recordedRefusal(ctx, in, v, correlationID, f.kind, f.r, f.recorded())
}

// recordedRefusal records r as a SECURITY_EVENT of kind on the request's signature, under the internal code (r's own when code is empty), then answers it;
// UNDETERMINED if the Record cannot take it. An event the per-agent limit drops (A1510 item 2, BEN-39 P7b) is logged with the correlation and the kind only
// (AGENT-13), and the refusal is answered as it is.
func (g *Gateway) recordedRefusal(ctx context.Context, in Inbound, v Verified, correlationID, kind string, r *Refusal, code string) *Refusal {
	recorded := r.Code
	if code != "" {
		recorded = code
	}
	err := g.c.Journal.Security(ctx, g.securityOf(in, v, correlationID, kind, recorded))
	switch {
	case errors.Is(err, ErrSecurityEventsLimited):
		slog.Info("agent security event suppressed by the per-agent limit", "correlation_id", correlationID, "kind", kind)
	case err != nil:
		slog.Warn("agent security event not recorded", "correlation_id", correlationID, "kind", kind)
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return r
}

// securityOf is the SECURITY_EVENT of one refusal: the token's tenant, principal and agent (the session the edge verified), the signature's hash, the code
// and the gateway's time (INV-21).
func (g *Gateway) securityOf(in Inbound, v Verified, correlationID, kind, code string) SecurityEvent {
	return SecurityEvent{TenantID: in.Agent.Tenant, CorrelationID: correlationID, PrincipalKind: in.Agent.PrincipalType, PrincipalID: in.Agent.ID, Kind: kind,
		AgentID: in.Agent.AgentID, SignatureSHA256: v.SignatureSHA256, Code: code, At: g.c.Now().UTC()}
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
