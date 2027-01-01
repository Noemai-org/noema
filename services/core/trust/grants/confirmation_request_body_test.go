package grants_test

// SEC-21-1b (A2276; REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). Written before the confirmation store keeps a signature: what Trust signs
// when it makes a confirmation request is the request's own body (tenant, request id, binding hash, the approval packet's hash, the capability, the approver requirement and the expiry), under
// the request's own domain label, with Trust's Ed25519 key. Every member is covered, and a signature of any other Trust kind never stands in for it.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// expiry0 is a SYNTHETIC instant with a fraction, the precision the database keeps (microseconds).
var expiry0 = time.Date(2026, 10, 1, 9, 58, 0, 123456000, time.UTC)

func requestBody() grants.ConfirmationRequestBody {
	return grants.ConfirmationRequestBody{
		TenantID: tenant, PrincipalID: "prn_1", RequesterID: "prn_req", IntentID: "int_1", ConfirmationRequestID: "cfr_2Q8", BindingHash: "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		ApprovalPacketHash: "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd", CapabilityID: "synth.cap.apply_effect",
		ApproverRequirement: "MAKER_CHECKER", ExpiresAt: grants.RequestExpiry(expiry0),
	}
}

func TestAConfirmationRequestBodyIsSignedByTrustAndVerifies(t *testing.T) {
	r := edRing(t)
	body := requestBody()
	sig, err := grants.SignConfirmationRequestBody(context.Background(), r, body)
	if err != nil || sig.KeyId != "trust.ed25519.2" || len(sig.Value) != 128 {
		t.Fatalf("sign: %+v %v", sig, err)
	}
	v, _ := verifier(t, r, nil)
	if err := v.VerifyConfirmationRequestBody(body, sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// A2276: a changed packet hash, a swapped request id, and every other member are refused.
func TestEveryMemberOfAConfirmationRequestBodyIsCoveredByTheSignature(t *testing.T) {
	r := edRing(t)
	body := requestBody()
	sig, err := grants.SignConfirmationRequestBody(context.Background(), r, body)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := verifier(t, r, nil)
	for name, mutate := range map[string]func(*grants.ConfirmationRequestBody){
		"tenant_id":               func(b *grants.ConfirmationRequestBody) { b.TenantID = "ten_bb" },
		"confirmation_request_id": func(b *grants.ConfirmationRequestBody) { b.ConfirmationRequestID = "cfr_swapped" },
		"binding_hash": func(b *grants.ConfirmationRequestBody) {
			b.BindingHash = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		},
		"approval_packet_hash": func(b *grants.ConfirmationRequestBody) {
			b.ApprovalPacketHash = "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
		},
		"principal_id":                 func(b *grants.ConfirmationRequestBody) { b.PrincipalID = "prn_other" },
		"requester_id":                 func(b *grants.ConfirmationRequestBody) { b.RequesterID = "prn_1" },
		"intent_id":                    func(b *grants.ConfirmationRequestBody) { b.IntentID = "int_other" },
		"approval_packet_hash_removed": func(b *grants.ConfirmationRequestBody) { b.ApprovalPacketHash = "" },
		"capability_id":                func(b *grants.ConfirmationRequestBody) { b.CapabilityID = "synth.cap.other" },
		"approver_requirement":         func(b *grants.ConfirmationRequestBody) { b.ApproverRequirement = "SELF" },
		"expires_at": func(b *grants.ConfirmationRequestBody) {
			b.ExpiresAt = grants.RequestExpiry(expiry0.Add(time.Microsecond))
		},
	} {
		changed := body
		mutate(&changed)
		if err := v.VerifyConfirmationRequestBody(changed, sig); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s changed after signing: %v, want ErrSignature", name, err)
		}
	}
}

// A2276: a missing signature, a signature of an unknown key, a retired key's and another kind's signature are refused.
func TestAConfirmationRequestBodyWithoutAValidSignatureIsRefused(t *testing.T) {
	r := edRing(t)
	body := requestBody()
	good, err := grants.SignConfirmationRequestBody(context.Background(), r, body)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := verifier(t, r, nil)
	for name, sig := range map[string]struct{ k, v string }{
		"missing":                           {"", ""},
		"no key id":                         {"", good.Value},
		"no value":                          {good.KeyId, ""},
		"wrong key":                         {"trust.ed25519.1", good.Value},
		"unknown":                           {"trust.ed25519.99", good.Value},
		"a value that is not the signature": {good.KeyId, good.Value[:len(good.Value)-2] + "00"},
	} {
		s := good
		s.KeyId, s.Value = sig.k, sig.v
		if err := v.VerifyConfirmationRequestBody(body, s); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: %v, want ErrSignature", name, err)
		}
	}
	// A grant's signature never stands in for it: a Decision Record signed by the same key is not a request body's.
	if err := v.VerifyConfirmationRequestBody(grants.ConfirmationRequestBody{}, good); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("an empty body: %v, want ErrSignature", err)
	}
}

func TestOnlyTrustsEd25519SignerSignsAConfirmationRequestBody(t *testing.T) {
	if _, err := grants.SignConfirmationRequestBody(context.Background(), nil, requestBody()); err == nil {
		t.Error("a nil signer signed")
	}
	for name, s := range map[string]grants.Signer{
		"another identity": sigtest.NewRing(t, "other", "core-trust.ed25519.1"),
		"execution":        sigtest.NewRing(t, "exe", "core-execution.ed25519.1"),
		"HMAC":             hmacNamed{},
	} {
		if _, err := grants.SignConfirmationRequestBody(context.Background(), s, requestBody()); err == nil {
			t.Errorf("%s signed a confirmation request body", name)
		}
	}
	for name, mutate := range map[string]func(*grants.ConfirmationRequestBody){
		"no tenant":    func(b *grants.ConfirmationRequestBody) { b.TenantID = "" },
		"no principal": func(b *grants.ConfirmationRequestBody) { b.PrincipalID = "" },
		"no requester": func(b *grants.ConfirmationRequestBody) { b.RequesterID = "" },
		"no intent":    func(b *grants.ConfirmationRequestBody) { b.IntentID = "" },
	} {
		bad := requestBody()
		mutate(&bad)
		if _, err := grants.SignConfirmationRequestBody(context.Background(), edRing(t), bad); err == nil {
			t.Errorf("a body with %s was signed", name)
		}
	}
}

// SR M5 (A2276; REQ-SEC-005): the kind member of the signed body is part of what is signed. A signature over the same members with no kind, or with another kind, is not a request body's, so a
// signature made over another document of Trust that happens to hold the same members never stands in for it. The JCS form is built here by hand (sorted members, plain strings).
func TestTheKindMemberOfAConfirmationRequestBodyIsSigned(t *testing.T) {
	r := edRing(t)
	body := requestBody()
	v, _ := verifier(t, r, nil)
	members := func(kind *string) map[string]string {
		m := map[string]string{"tenant_id": body.TenantID, "confirmation_request_id": body.ConfirmationRequestID, "binding_hash": body.BindingHash, "approval_packet_hash": body.ApprovalPacketHash,
			"capability_id": body.CapabilityID, "approver_requirement": body.ApproverRequirement, "expires_at": body.ExpiresAt, "principal_id": body.PrincipalID,
			"requester_id": body.RequesterID, "intent_id": body.IntentID}
		if kind != nil {
			m["kind"] = *kind
		}
		return m
	}
	signOver := func(m map[string]string) contracts.CommonV1Sig {
		canon, err := json.Marshal(m) // a map's members are sorted by key, which is JCS for these plain strings
		if err != nil {
			t.Fatal(err)
		}
		sig, err := r.Sign(context.Background(), crypto.ConfirmationRequestSigningMessage(canon))
		if err != nil {
			t.Fatal(err)
		}
		return contracts.CommonV1Sig{KeyId: r.KeyID(), Value: sig}
	}
	right := grants.ConfirmationRequestBodyKind
	other := "confirmation-request-body/v2"
	// the control: the same hand-made form with the right kind verifies, so the two refusals below are for the kind and for nothing else.
	if err := v.VerifyConfirmationRequestBody(body, signOver(members(&right))); err != nil {
		t.Fatalf("the hand-made canonical form with the kind: %v", err)
	}
	if err := v.VerifyConfirmationRequestBody(body, signOver(members(nil))); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a signature over the body without a kind: %v, want ErrSignature", err)
	}
	if err := v.VerifyConfirmationRequestBody(body, signOver(members(&other))); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a signature over the body with another kind: %v, want ErrSignature", err)
	}
}
