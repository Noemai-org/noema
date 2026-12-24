package grants_test

// SEC-21-1 (REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). Written before Trust signs a confirmation request: the confirmation request
// (confirmation-request.v1) is a Trust object, so it is signed by Trust's Ed25519 key through the same Signer and verified through the same Verifier as a grant, under its own domain label, and
// a signature of any other Trust kind never stands in for it. Nothing here uses an HMAC key.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func confirmationRequest() contracts.ConfirmationRequestV1 {
	return contracts.ConfirmationRequestV1{
		SchemaVersion: "1.0", TenantId: tenant, CorrelationId: "corr_4c21f9", ConfirmationRequestId: "cfr_2Q8", DecisionId: "dec_9F1",
		BindingHash:         "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		ApproverRequirement: "MAKER_CHECKER",
		Display: contracts.ConfirmationRequestV1Display{Action: "Open a case", Target: "SYNTHETIC target ending 2144", EvidenceSummaryRef: "evs_51A",
			PolicyVersion: "pol.sample@3.2"},
		ExpiresAt: "2026-10-01T09:58:00Z",
	}
}

func signedConfirmationRequest(t *testing.T, s grants.Signer) contracts.ConfirmationRequestV1 {
	t.Helper()
	r := confirmationRequest()
	sig, err := grants.SignConfirmationRequest(context.Background(), s, r)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	r.Sig = sig
	return r
}

// REQ-SEC-005: a confirmation request is signed under Trust's newest key and verifies through the Verifier and through the registry.
func TestAConfirmationRequestIsSignedByTrustAndVerifies(t *testing.T) {
	r := edRing(t)
	cr := signedConfirmationRequest(t, r)
	if cr.Sig.KeyId != "trust.ed25519.2" || len(cr.Sig.Value) != 128 {
		t.Fatalf("signed under %q with a value of %d characters", cr.Sig.KeyId, len(cr.Sig.Value))
	}
	v, reg := verifier(t, r, nil)
	if err := v.VerifyConfirmationRequest(cr); err != nil {
		t.Fatalf("the Verifier: %v", err)
	}
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.ConfirmationRequestV1, tenant, doc(t, cr)); err != nil {
		t.Fatalf("the registry: %v", err)
	}
}

// REQ-SEC-005, INV-12: every member of the request is covered, so a changed display, tenant, binding, requirement, expiry or decision is a signature failure.
func TestEveryMemberOfAConfirmationRequestIsCoveredByTheSignature(t *testing.T) {
	r := edRing(t)
	cr := signedConfirmationRequest(t, r)
	v, _ := verifier(t, r, nil)
	for name, mutate := range map[string]func(*contracts.ConfirmationRequestV1){
		"schema_version":          func(c *contracts.ConfirmationRequestV1) { c.SchemaVersion = "1.1" },
		"tenant_id":               func(c *contracts.ConfirmationRequestV1) { c.TenantId = "ten_bb" },
		"correlation_id":          func(c *contracts.ConfirmationRequestV1) { c.CorrelationId = "corr_other" },
		"confirmation_request_id": func(c *contracts.ConfirmationRequestV1) { c.ConfirmationRequestId = "cfr_other" },
		"decision_id":             func(c *contracts.ConfirmationRequestV1) { c.DecisionId = "dec_other" },
		"binding_hash": func(c *contracts.ConfirmationRequestV1) {
			c.BindingHash = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		},
		"approver_requirement": func(c *contracts.ConfirmationRequestV1) { c.ApproverRequirement = "SELF" },
		"display.action":       func(c *contracts.ConfirmationRequestV1) { c.Display.Action = "Close a case record" },
		"display.target":       func(c *contracts.ConfirmationRequestV1) { c.Display.Target = "another target" },
		"display.evidence":     func(c *contracts.ConfirmationRequestV1) { c.Display.EvidenceSummaryRef = "evs_other" },
		"display.policy":       func(c *contracts.ConfirmationRequestV1) { c.Display.PolicyVersion = "pol.sample@3.3" },
		"expires_at":           func(c *contracts.ConfirmationRequestV1) { c.ExpiresAt = "2026-10-01T10:58:00Z" },
	} {
		c := cr
		mutate(&c)
		if err := v.VerifyConfirmationRequest(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s changed after signing: %v", name, err)
		}
	}
}

// INV-03, REQ-SEC-005: only Trust's Ed25519 signer signs a confirmation request: another identity's key, an HMAC-named key and a nil signer sign nothing.
func TestOnlyTrustsEd25519SignerSignsAConfirmationRequest(t *testing.T) {
	for name, s := range map[string]grants.Signer{
		"another identity": sigtest.NewRing(t, "other", "core-trust.ed25519.1"),
		"execution":        sigtest.NewRing(t, "exe", "core-execution.ed25519.1"),
		"nil":              nil,
	} {
		if _, err := grants.SignConfirmationRequest(context.Background(), s, confirmationRequest()); err == nil {
			t.Errorf("%s signed a confirmation request", name)
		}
	}
	if _, err := grants.SignConfirmationRequest(context.Background(), hmacNamed{}, confirmationRequest()); err == nil {
		t.Error("a signer that names HMAC signed a confirmation request")
	}
}

type hmacNamed struct{}

func (hmacNamed) KeyID() string                                { return "trust.ed25519.1" }
func (hmacNamed) Algorithm() string                            { return "hmac-sha256" }
func (hmacNamed) Sign(context.Context, []byte) (string, error) { return "00", nil }

// INV-03 (fail closed): a signer that fails gives no signature, so no request is created signed.
func TestASignerThatFailsSignsNoConfirmationRequest(t *testing.T) {
	s := ringSigner{Ring: edRing(t), err: errors.New("the key service is down")}
	if _, err := grants.SignConfirmationRequest(context.Background(), s, confirmationRequest()); err == nil {
		t.Fatal("a failing signer signed")
	}
}

// REQ-SEC-005: domain separation. A signature of a grant, of a Decision Record or over the bare JCS is not a confirmation request's signature.
func TestAnotherKindsSignatureIsNotAConfirmationRequestsSignature(t *testing.T) {
	r := edRing(t)
	v, _ := verifier(t, r, nil)
	cr := confirmationRequest()
	body := doc(t, cr)
	for name, msg := range map[string][]byte{
		"grant label":           crypto.GrantSigningMessage(mustCanon(t, body)),
		"decision record label": crypto.SigningMessage(crypto.DecisionRecordLabelV2, mustCanon(t, body)),
		"bare":                  mustCanon(t, body),
	} {
		sig, err := r.Sign(context.Background(), msg)
		if err != nil {
			t.Fatal(err)
		}
		c := cr
		c.Sig = contracts.CommonV1Sig{KeyId: r.KeyID(), Value: sig}
		if err := v.VerifyConfirmationRequest(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a signature under the %s verified as a confirmation request: %v", name, err)
		}
	}
}

// REQ-SEC-005, REQ-TRU-009: a retired key replays and authorises nothing, a revoked key does neither; the wrong key and the unknown key are refused.
func TestAConfirmationRequestUnderARetiredRevokedWrongOrUnknownKeyAuthorisesNothing(t *testing.T) {
	r := edRing(t)
	cr := signedConfirmationRequest(t, r)
	raw := doc(t, cr)
	for name, status := range map[string]sigverify.Status{"retired": sigverify.StatusRetired, "revoked": sigverify.StatusRevoked} {
		v, reg := verifier(t, r, map[string]sigverify.Status{"trust.ed25519.2": status})
		if err := v.VerifyConfirmationRequest(cr); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: authorised: %v", name, err)
		}
		replay := reg.VerifyDocument(sigverify.PurposeReplay, sigverify.ConfirmationRequestV1, tenant, raw)
		if (name == "retired") != (replay == nil) {
			t.Errorf("%s: replay result %v", name, replay)
		}
	}
	wrong := sigtest.NewRing(t, "another", "trust.ed25519.2", "trust.ed25519.1")
	vw, err := grants.NewVerifier(wrong.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := vw.VerifyConfirmationRequest(cr); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("wrong key: %v", err)
	}
	cr.Sig.KeyId = "trust.ed25519.9"
	v, _ := verifier(t, r, nil)
	if err := v.VerifyConfirmationRequest(cr); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("unknown key: %v", err)
	}
}

// REQ-SEC-005 (rotation overlap, SEC-09): while two Trust keys are active a request signed under either verifies; once the older is retired a request under it authorises nothing.
func TestAConfirmationRequestSurvivesTheRotationOverlapAndNotTheRetirement(t *testing.T) {
	r := edRing(t)
	crNew := signedConfirmationRequest(t, r)
	crOld := confirmationRequest()
	sig, err := grants.SignConfirmationRequest(context.Background(), roleKey{r: r, id: "trust.ed25519.1"}, crOld)
	if err != nil {
		t.Fatal(err)
	}
	crOld.Sig = sig
	v, _ := verifier(t, r, nil)
	for name, c := range map[string]contracts.ConfirmationRequestV1{"newest": crNew, "older": crOld} {
		if err := v.VerifyConfirmationRequest(c); err != nil {
			t.Errorf("%s under the overlap: %v", name, err)
		}
	}
	vr, _ := verifier(t, r, map[string]sigverify.Status{"trust.ed25519.1": sigverify.StatusRetired})
	if err := vr.VerifyConfirmationRequest(crOld); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a request under the retired key authorised: %v", err)
	}
	if err := vr.VerifyConfirmationRequest(crNew); err != nil {
		t.Errorf("a request under the active key was refused: %v", err)
	}
}

// roleKey signs under a named key of a synthetic ring.
type roleKey struct {
	r  *sigtest.Ring
	id string
}

func (k roleKey) KeyID() string                                      { return k.id }
func (k roleKey) Algorithm() string                                  { return "ed25519" }
func (k roleKey) Sign(ctx context.Context, m []byte) (string, error) { return k.r.SignWith(k.id, m) }

func mustCanon(t *testing.T, raw []byte) []byte {
	t.Helper()
	var m map[string]any
	if err := jsonUnmarshalNumber(raw, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "sig")
	c, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func jsonUnmarshalNumber(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(v)
}
