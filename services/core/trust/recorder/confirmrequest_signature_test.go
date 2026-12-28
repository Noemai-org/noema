package recorder_test

// SEC-21-1b (A2276; REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12; SoT §47.4, F-5). Written before the Writer signs: a CONFIRM's request row carries Trust's signature over the request's body
// (tenant, request id, binding hash, packet hash, capability, requirement, expiry) and the key ID that made it, written with the row (the row is immutable, so it cannot be added later). The body
// is rebuilt here from the stored row alone, the way a reader of the row would, and verified with Trust's verifier; a changed packet hash, a swapped request id or a wrong key all fail.
// Real PostgreSQL. SYNTHETIC keys and data.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

type storedRequestSig struct {
	body      grants.ConfirmationRequestBody
	signature string
	keyID     string
}

func (w *world) storedRequestSig(t *testing.T, requestID string) storedRequestSig {
	t.Helper()
	var (
		s        storedRequestSig
		expires  time.Time
		sig, kid *string
		packet   string
	)
	if err := w.admin.QueryRow(ctx(t), `SELECT tenant_id, principal_id, requester_id, intent_id, confirmation_request_id, binding_hash, COALESCE(approval_packet_hash, ''), capability_id, requirement, expires_at, signature, sig_key_id
		FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenant, requestID).
		Scan(&s.body.TenantID, &s.body.PrincipalID, &s.body.RequesterID, &s.body.IntentID, &s.body.ConfirmationRequestID, &s.body.BindingHash, &packet, &s.body.CapabilityID, &s.body.ApproverRequirement, &expires, &sig, &kid); err != nil {
		t.Fatal(err)
	}
	s.body.ApprovalPacketHash = packet
	s.body.ExpiresAt = grants.RequestExpiry(expires)
	if sig != nil {
		s.signature = *sig
	}
	if kid != nil {
		s.keyID = *kid
	}
	return s
}

func (s storedRequestSig) sig() contracts.CommonV1Sig {
	return contracts.CommonV1Sig{KeyId: s.keyID, Value: s.signature}
}

// A2276: the row of a CONFIRM's request holds a signature and the key ID, and the body rebuilt from the row verifies.
func TestAConfirmationRequestIsStoredWithTrustsSignatureOverItsBody(t *testing.T) {
	w := newWorld(t)
	res, err := w.write(t, confirmRequest(t, w, "evs_01ABC", true), true)
	if err != nil {
		t.Fatal(err)
	}
	s := w.storedRequestSig(t, res.ConfirmationRequestID)
	if s.body.PrincipalID == "" || s.body.RequesterID == "" || s.body.IntentID == "" {
		t.Fatalf("the row names principal %q, requester %q, intent %q, want all three", s.body.PrincipalID, s.body.RequesterID, s.body.IntentID)
	}
	if s.signature == "" || s.keyID == "" {
		t.Fatalf("the request row holds signature %q and key %q, want both", s.signature, s.keyID)
	}
	if err := w.keys.V.VerifyConfirmationRequestBody(s.body, s.sig()); err != nil {
		t.Fatalf("the body rebuilt from the row does not verify: %v", err)
	}
}

// A2276: a changed packet hash, a swapped request id, a changed capability or requirement, a moved expiry and a wrong key all fail against the stored signature.
func TestAStoredConfirmationRequestSignatureRefusesAChangedBodyAndAWrongKey(t *testing.T) {
	w := newWorld(t)
	res, err := w.write(t, confirmRequest(t, w, "evs_01ABC", true), true)
	if err != nil {
		t.Fatal(err)
	}
	s := w.storedRequestSig(t, res.ConfirmationRequestID)
	for name, mutate := range map[string]func(*grants.ConfirmationRequestBody){
		"a packet hash":    func(b *grants.ConfirmationRequestBody) { b.ApprovalPacketHash = "sha256:" + letters(4) + letters(4) },
		"the principal":    func(b *grants.ConfirmationRequestBody) { b.PrincipalID = "prn_other" },
		"the requester":    func(b *grants.ConfirmationRequestBody) { b.RequesterID = "prn_other" },
		"the intent":       func(b *grants.ConfirmationRequestBody) { b.IntentID = "int_other" },
		"a request id":     func(b *grants.ConfirmationRequestBody) { b.ConfirmationRequestID = "cfr_swapped01" },
		"the capability":   func(b *grants.ConfirmationRequestBody) { b.CapabilityID = "synth.cap.other" },
		"the requirement":  func(b *grants.ConfirmationRequestBody) { b.ApproverRequirement = "MAKER_CHECKER" },
		"the expiry":       func(b *grants.ConfirmationRequestBody) { b.ExpiresAt = "2099-01-01T00:00:00.000000Z" },
		"the binding hash": func(b *grants.ConfirmationRequestBody) { b.BindingHash = "sha256:" + letters(5) + letters(5) },
	} {
		body := s.body
		mutate(&body)
		if err := w.keys.V.VerifyConfirmationRequestBody(body, s.sig()); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s changed: %v, want ErrSignature", name, err)
		}
	}
	other := s.sig()
	other.KeyId = "trust.ed25519.99"
	if err := w.keys.V.VerifyConfirmationRequestBody(s.body, other); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a wrong key: %v, want ErrSignature", err)
	}
}

// A2276: a request with no packet is signed too, and its body names no packet.
func TestAConfirmationRequestMadeWithNoPacketIsStillSigned(t *testing.T) {
	w := newWorld(t)
	res, err := w.write(t, confirmRequest(t, w, "evs_01ABC", true), true)
	if err != nil {
		t.Fatal(err)
	}
	s := w.storedRequestSig(t, res.ConfirmationRequestID)
	if s.body.ApprovalPacketHash != "" {
		t.Fatalf("a request made with no packet spec holds the packet hash %q", s.body.ApprovalPacketHash)
	}
	if err := w.keys.V.VerifyConfirmationRequestBody(s.body, s.sig()); err != nil {
		t.Fatalf("a request with no packet: %v", err)
	}
}

// A2276: a request made with a packet signs the packet's hash: the body rebuilt from the row names it and verifies, and the same body with the packet taken out, or another hash in, does not.
func TestAConfirmationRequestMadeWithAPacketSignsThePacketHash(t *testing.T) {
	w := newWorld(t)
	r := confirmRequest(t, w, "evs_01ABC", true)
	r.ConfirmationRequest.Packet = packetSpec()
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	s := w.storedRequestSig(t, res.ConfirmationRequestID)
	if s.body.ApprovalPacketHash == "" {
		t.Fatal("the request row holds no packet hash")
	}
	if err := w.keys.V.VerifyConfirmationRequestBody(s.body, s.sig()); err != nil {
		t.Fatalf("a request with a packet: %v", err)
	}
	for name, hash := range map[string]string{"the packet taken out": "", "another packet": "sha256:" + letters(4) + letters(4)} {
		b := s.body
		b.ApprovalPacketHash = hash
		if err := w.keys.V.VerifyConfirmationRequestBody(b, s.sig()); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: %v, want ErrSignature", name, err)
		}
	}
}
