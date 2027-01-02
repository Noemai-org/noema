package proposalgateway

// ING-01 release 2: the door on the RFC 9421 Verifier (design v4.3 §5.3; A2068, A2214, A2245, A2248; INV-12; AGENT-25 SYNTHETIC throughout). A proposal is checked
// under the profile, against Noema's configured public address, with the tenant's own nonce memory. The legacy proposal header no longer admits a proposal.

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The baseline: a proposal signed under the profile, to the public address, is admitted, recorded first, and spends its nonce.
func TestING01Release2AProposalSignedUnderTheProfileIsAdmitted(t *testing.T) {
	w := newWorld(t, true)
	if _, r := w.propose(w.good()); r != nil {
		t.Fatalf("refused: %+v", r)
	}
	if len(w.j.got) != 1 || w.a.calls != 1 || len(w.nonces.seen) != 1 {
		t.Fatalf("received %d, admitted %d, nonces claimed %d; want one each", len(w.j.got), w.a.calls, len(w.nonces.seen))
	}
}

// The legacy header alone, however well signed, no longer admits a proposal: one profile (A2068). It reads as every credential fault, and is recorded as one.
func TestING01Release2TheLegacyHeaderAloneNoLongerAdmitsAProposal(t *testing.T) {
	w := newWorld(t, true)
	in := w.legacySigned(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))
	_, r := w.propose(in)
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
		t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED 401", r)
	}
	if len(w.j.got) != 0 || w.a.calls != 0 || len(w.j.security) != 1 || w.j.security[0].Kind != kindSignatureInvalid {
		t.Fatalf("received %d, admitted %d, recorded %+v; want one SIGNATURE_INVALID and nothing else", len(w.j.got), w.a.calls, w.j.security)
	}
}

// Replay (A2248): the same signed request twice is refused the second time, before anything of it is recorded as received.
func TestING01Release2TheSameSignedRequestTwiceIsRefused(t *testing.T) {
	w := newWorld(t, true)
	in := w.good()
	if _, r := w.propose(in); r != nil {
		t.Fatalf("first: %+v", r)
	}
	again := in
	again.Request = in.Request.Clone(t.Context())
	_, r := w.propose(again)
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
		t.Fatalf("the replay: %+v; want CREDENTIALS_REFUSED", r)
	}
	if len(w.j.got) != 1 || w.a.calls != 1 {
		t.Fatalf("received %d, admitted %d; the replay must reach neither", len(w.j.got), w.a.calls)
	}
}

// A2214, A2245: a request whose Host is not Noema's configured public address is refused, however it is signed.
func TestING01Release2AnotherHostIsRefused(t *testing.T) {
	w := newWorld(t, true)
	if _, r := w.propose(w.good()); r != nil { // the same request to the public address is admitted
		t.Fatalf("baseline refused: %+v", r)
	}
	in := w.good()
	in.Request.Host = "noema.attacker.example"
	if _, r := w.propose(in); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
		t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED", r)
	}
	if len(w.j.got) != 1 || w.a.calls != 1 {
		t.Fatal("a request to another host was received or admitted")
	}
}

// Another tenant's Verifier never checks this tenant's request: a tenant the door has no Verifier for is refused.
func TestING01Release2ATenantWithNoVerifierIsRefused(t *testing.T) {
	w := newWorld(t, true)
	if _, r := w.propose(w.good()); r != nil { // the baseline, on the rig's own Verifier
		t.Fatalf("baseline refused: %+v", r)
	}
	w.g.v.requests = TenantVerifiers{"ten_SYNTH99": tenantVerifiers(t, w.clk, w.nonces)[tTenant]}
	if _, r := w.propose(w.good()); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
		t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED", r)
	}
	if w.a.calls != 1 {
		t.Fatal("admitted under another tenant's Verifier")
	}
}

// A nonce memory that cannot answer is never an acceptance: TRY_LATER, nothing received or admitted.
func TestING01Release2ANonceMemoryThatCannotAnswerIsNeverAnAcceptance(t *testing.T) {
	w := newWorld(t, true)
	w.nonces.fail = errors.New("SYNTHETIC: the memory is down")
	_, r := w.propose(w.good())
	if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassTRYLATER || r.Code != "DEPENDENCY_UNAVAILABLE" {
		t.Fatalf("refusal %+v; want DEPENDENCY_UNAVAILABLE as TRY_LATER", r)
	}
	if len(w.j.got) != 0 || w.a.calls != 0 {
		t.Fatal("a proposal whose nonce could not be claimed was received or admitted")
	}
}

// Peek reads the profile member's keyid and value, and refuses a request with no profile signature.
func TestING01Release2PeekReadsTheProfileKeyID(t *testing.T) {
	w := newWorld(t, true)
	kid, sig, err := proposalsig.Peek(w.good().Header)
	if err != nil || kid != "agk_SYNTH01" || len(sig) != 64 {
		t.Fatalf("peek %q %d %v", kid, len(sig), err)
	}
	if _, _, err := proposalsig.Peek(http.Header{}); err == nil {
		t.Fatal("a request with no signature was peeked")
	}
}

// The gateway acts only on the request it verified: a method or path that is not the verified request's own is refused.
func TestING01Release2TheGatewayActsOnlyOnTheRequestItVerified(t *testing.T) {
	for name, edit := range map[string]func(in *Inbound){
		"another path":   func(in *Inbound) { in.Path = "/v1/other" },
		"another method": func(in *Inbound) { in.Method = http.MethodPut },
		"no request":     func(in *Inbound) { in.Request = nil },
	} {
		w := newWorld(t, true)
		in := w.good()
		edit(&in)
		if _, r := w.propose(in); r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || w.a.calls != 0 {
			t.Errorf("%s: %+v, admitted %d; want CREDENTIALS_REFUSED and nothing admitted", name, r, w.a.calls)
		}
	}
}

// The gateway is not composed without the RFC 9421 check: there is no proposal path on the legacy header alone.
func TestING01Release2TheGatewayNeedsTheRequestCheck(t *testing.T) {
	w := newWorld(t, true)
	c := w.g.c
	c.Requests = nil
	if _, err := New(c); err == nil {
		t.Fatal("a gateway was composed without the RFC 9421 check")
	}
}
