package proposalgateway

// BEN-39 P6, A1679 on noema#1588 (SR B1; A1518; A1490 D3 and its fifth amendment; EC-E16): a refusal after a valid agent session is in the Record before it is
// answered, and a signature that was refused is answered with its recorded refusal and never evaluated again.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/record/chain"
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
			diagnoseRecordFailure("refused-signature", err)
			return undetermined("RECORD_INTEGRITY_FAILURE")
		}
		if found {
			return answerFor(code)
		}
	}
	if signedRequest(f) {
		if r := g.overSignedLimit(ctx, in); r != nil {
			return r
		}
	}
	switch {
	case f == nil:
		return nil
	case f.shape:
		if err := g.c.Admit.Reject(ctx, v.Session, correlationID, []understanding.Reason{understanding.ReasonShape}); err != nil {
			diagnoseRecordFailure("reject-shape", err)
			return undetermined("RECORD_INTEGRITY_FAILURE")
		}
	}
	if f.kind == "" {
		return f.r
	}
	return g.recordedRefusal(ctx, g.c.Journal, in, v, correlationID, f.kind, f.r, f.recorded())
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
		diagnoseRecordFailure("agent-rate", err)
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return nil
}

// recordedRefusal records r through w (the request's Held while it holds its key, so on the hold's connection, A1727) as a SECURITY_EVENT of kind on the request's signature, under the internal code (r's own when code is empty), then answers it;
// UNDETERMINED if the Record cannot take it. An event the per-agent limit drops (A1510 item 2, BEN-39 P7b) is logged with the correlation and the kind only
// (AGENT-13), and the refusal is answered as it is.
func (g *Gateway) recordedRefusal(ctx context.Context, w securityWriter, in Inbound, v Verified, correlationID, kind string, r *Refusal, code string) *Refusal {
	recorded := r.Code
	if code != "" {
		recorded = code
	}
	err := w.Security(ctx, g.securityOf(in, v, correlationID, kind, recorded))
	switch {
	case errors.Is(err, ErrSecurityEventsLimited):
		slog.Info("agent security event suppressed by the per-agent limit", "correlation_id", correlationID, "kind", kind)
		if slices.Contains(signedKinds, kind) { // its evaluated result is not in the Record: it is not the answer (A1518; BO2 merge decision 4)
			return refusedAgentRate
		}
	case err != nil:
		diagnoseRecordFailure("security-event", err)
		slog.Warn("agent security event not recorded", "correlation_id", correlationID, "kind", kind)
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return r
}

// kindInFlight is the SecurityKind of PROPOSAL_IN_FLIGHT: a second request with the key of a proposal being admitted now.
const kindInFlight = "IDEMPOTENCY_COLLISION"

// inFlight records PROPOSAL_IN_FLIGHT, then answers it (A1679, EL on noema#1588: a refusal after a valid session is recorded). The event names no signature:
// TRY_LATER is the class whose identical request may succeed unchanged (errors.v5), so the identical request must never be answered again from the Record.
func (g *Gateway) inFlight(ctx context.Context, w securityWriter, in Inbound, correlationID string) *Refusal {
	return g.recordedRefusal(ctx, w, in, Verified{}, correlationID, kindInFlight, refuse(http.StatusConflict, "PROPOSAL_IN_FLIGHT"), "")
}

// Oversized answers a body over the agent routes' limit (A1679, EL on noema#1588). The agent session verified, so the refusal is recorded before it is answered:
// a SECURITY_EVENT SIGNATURE_INVALID (the signature over the body as sent cannot be established on bytes the edge did not read) with INPUT_INVALID, naming the
// signature header's hash when the header can be read. UNDETERMINED if the Record cannot take it.
func (g *Gateway) Oversized(ctx context.Context, a session.AgentPrincipal, h http.Header, correlationID string) *Refusal {
	if !g.c.Enabled {
		return refusedModeOff
	}
	var v Verified
	if params, err := proposalsig.ParseHeader(h.Values(proposalsig.Header)); err == nil {
		v.SignatureSHA256 = sigHash(params.Signature)
	}
	return g.recordedRefusal(ctx, g.c.Journal, Inbound{Agent: a}, v, correlationID, kindSignatureInvalid, refusedRequest("INPUT_INVALID"), "")
}

// signedRequest is true when the agent's key signed the request: it verified, or verify refused it after the signature held (a body fault, or a kind of the
// signed class). A request refused before the signature held, or with no session, is not.
func signedRequest(f *failure) bool {
	return f == nil || f.shape || slices.Contains(signedKinds, f.kind)
}

// overSignedLimit refuses a request the agent's key signed while the agent's signed class of SECURITY_EVENTs is over its limit, before it is evaluated (A1510
// item 2 against A1518, AGENT-20: BO2 merge decision 4). An event over the limit may be dropped, but then no signed request of the agent is answered with an
// evaluated result until the class is below its limit again. The unsigned class is never read here, so a stolen token that fills it blocks none of the agent's
// signed requests (A1683). A Record that cannot answer is UNDETERMINED. The read takes no lock: two requests that both read the class below its limit are
// caught when their events are appended (recordedRefusal).
func (g *Gateway) overSignedLimit(ctx context.Context, in Inbound) *Refusal {
	over, err := g.c.Journal.SecurityLimited(ctx, in.Agent.Tenant, in.Agent.AgentID, g.c.Now().UTC())
	if err != nil {
		diagnoseRecordFailure("security-limited", err)
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	if over {
		slog.Info("agent request refused while its signed security events are over the per-agent limit", "agent_id", in.Agent.AgentID)
		return refusedAgentRate
	}
	return nil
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
	case "IDEMPOTENCY_CONFLICT", "REQUEST_ID_REUSED", "INPUT_INVALID":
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
