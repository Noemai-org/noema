package proposalgateway

// BEN-39 P6, EL's note on noema#1588 under the Architect's ruling A1679 ("refusals after a valid session must be recorded"; A1510 item 2; EC-E16; AGENT-13):
// a body over the intake's limit and a proposal in flight are refused after the agent session verified, so each is in the Record before it is answered. The
// in-flight refusal names no signature: TRY_LATER is the class whose identical request may succeed unchanged (errors.v5), so the identical request is never
// answered again from the Record. SYNTHETIC data throughout (AGENT-25).

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1679, EL on noema#1588: a body over the limit, on a valid agent session, is a SECURITY_EVENT before the refusal (the signature over the body as sent cannot
// be established on bytes the edge did not read: SIGNATURE_INVALID, with INPUT_INVALID as its code); nothing is received. A Record that cannot take it is UNDETERMINED.
func TestAnOversizedBodyIsRecordedBeforeItIsRefused(t *testing.T) {
	s := serve(t, int64(len(tBody)-1))
	resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(out), `"REQUEST_REFUSED"`) || len(s.j.got) != 0 {
		t.Fatalf("%d %s, received %d; want REQUEST_REFUSED and nothing received", resp.StatusCode, out, len(s.j.got))
	}
	s.j.mu.Lock()
	events := append([]SecurityEvent(nil), s.j.security...)
	s.j.mu.Unlock()
	if len(events) != 1 {
		t.Fatalf("%d security events; want the oversized body recorded once", len(events))
	}
	e := events[0]
	if e.Kind != kindSignatureInvalid || e.Code != "INPUT_INVALID" || e.TenantID != tTenant || e.PrincipalID != "usr_SYNTH01" || e.AgentID != "agt_SYNTH01" ||
		!strings.HasPrefix(e.SignatureSHA256, "sha256:") || e.CorrelationID == "" {
		t.Fatalf("event %+v; want SIGNATURE_INVALID with INPUT_INVALID, the session's principal and agent, the signature's hash and the correlation", e)
	}
	s.j.mu.Lock()
	s.j.secErr = errors.New("SYNTHETIC: the Record is down")
	s.j.mu.Unlock()
	if resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath); resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(out), `"UNDETERMINED"`) {
		t.Fatalf("%d %s; want UNDETERMINED when the Record cannot take the refusal", resp.StatusCode, out)
	}
}

// A1679, EL on noema#1588: PROPOSAL_IN_FLIGHT, from the hold or from the receipt's own lock, is a SECURITY_EVENT before the refusal, naming no signature; the same
// request once the key is free is received, not answered from the Record. A Record that cannot take the refusal is UNDETERMINED.
func TestAProposalInFlightIsRecordedBeforeItIsRefused(t *testing.T) {
	key := tTenant + "|usr_SYNTH01|agt_SYNTH01|0b1c2d3e-4f50-4617-8899-aabbccddeeff"
	w := newWorld(t, true)
	w.j.held = map[string]bool{key: true}
	in := w.good()
	if _, r := w.propose(in); r == nil || r.Code != "PROPOSAL_IN_FLIGHT" || r.Class != contracts.ErrorsV5AgentReasonClassTRYLATER {
		t.Fatalf("a held key: %+v; want PROPOSAL_IN_FLIGHT", r)
	}
	if len(w.j.security) != 1 || w.j.security[0].Kind != "IDEMPOTENCY_COLLISION" || w.j.security[0].Code != "PROPOSAL_IN_FLIGHT" || w.j.security[0].SignatureSHA256 != "" ||
		w.j.security[0].CorrelationID != "corr_SYNTH01" {
		t.Fatalf("events %+v; want one IDEMPOTENCY_COLLISION with PROPOSAL_IN_FLIGHT, naming no signature", w.j.security)
	}
	w.j.held = nil
	// The same proposal, signed again: its nonce worked once (A2248), so the agent's retry is a new signature over the same request_id and body.
	if got, r := w.propose(w.good()); r != nil || got.ProposalId == "" {
		t.Fatalf("the same request once the key is free: %+v %+v; want it received", got, r)
	}

	w = newWorld(t, true)
	w.j.err = ErrInFlight // the receipt's own lock
	if _, r := w.propose(w.good()); r == nil || r.Code != "PROPOSAL_IN_FLIGHT" || len(w.j.security) != 1 || w.j.security[0].Code != "PROPOSAL_IN_FLIGHT" {
		t.Fatalf("the receipt's lock: %+v, events %+v; want PROPOSAL_IN_FLIGHT recorded first", r, w.j.security)
	}

	w = newWorld(t, true)
	w.j.held = map[string]bool{key: true}
	w.j.secErr = errors.New("SYNTHETIC: the Record is down")
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED {
		t.Fatalf("%+v; want UNDETERMINED when the Record cannot take the refusal", r)
	}
}

// A1518, A1679: a signature the Record holds an oversized-body refusal for is answered with that refusal again (REQUEST_REFUSED), never re-evaluated and never
// UNDETERMINED; and with Mode 2 off an oversized body is MODE_NOT_ENABLED with nothing written (A1499: off refuses before anything is read or written).
func TestAnOversizedBodysRefusalIsAnsweredAgainAndModeOffWritesNothing(t *testing.T) {
	w := newWorld(t, true)
	in := w.good()
	w.j.security = []SecurityEvent{{TenantID: tTenant, SignatureSHA256: sigHashOf(t, in), Code: "INPUT_INVALID", Kind: kindSignatureInvalid}}
	if _, r := w.propose(in); r == nil || r.Code != "INPUT_INVALID" || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || len(w.j.got) != 0 {
		t.Fatalf("%+v; want the recorded INPUT_INVALID answered again and nothing received", r)
	}
	off := newWorld(t, false)
	if r := off.g.Oversized(context.Background(), off.agent, off.good().Header, "corr_SYNTH01"); r != refusedModeOff || len(off.j.security) != 0 {
		t.Fatalf("%+v, events %+v; want MODE_NOT_ENABLED and nothing recorded", r, off.j.security)
	}
}
