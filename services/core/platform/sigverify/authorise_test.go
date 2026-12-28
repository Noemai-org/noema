// SEC-20 (P2 slice 2; REQ-SEC-005, REQ-EXE-001; SoT §47.4, INV-03, INV-29; SYNTHETIC keys, AGENT-25). Written before the live path uses the verifier: the live path
// holds an Authoriser (it can authorise and nothing else), a grant kind is signed only by the identity trust, and the Decision Record kinds are known.
package sigverify_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

var _ sigverify.Authoriser = (*sigverify.Registry)(nil)

var grantCanon = []byte(`{"grant_id":"grt_1","tenant_id":"ten_demo"}`)

func registryOf(t *testing.T, keys ...sigverify.Key) *sigverify.Registry {
	t.Helper()
	r, err := sigverify.NewRegistry(keys)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// REQ-SEC-005: Authorise accepts a grant of both majors signed by an active trust key.
func TestAuthoriseAcceptsATrustGrantOfBothMajors(t *testing.T) {
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	r := registryOf(t, k)
	for _, kind := range []sigverify.Kind{sigverify.GrantV1, sigverify.GrantV2} {
		if err := r.Authorise(edSigned(t, kind, k.ID, priv, grantCanon)); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

// SoT §47.4: HMAC never authorises. A key ID that looks like Ed25519 and holds an HMAC secret cannot be registered, and a real HMAC key is refused for authorisation.
func TestAuthoriseRefusesHMACAndARetiredOrRevokedKey(t *testing.T) {
	hm := hmacRegistry(t)
	s := sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_demo", KeyID: "grant.hmac.1", Value: crypto.Sign(fixtureSecret(), crypto.GrantSigningMessage(grantCanon)), Canon: grantCanon}
	if err := hm.Authorise(s); !errors.Is(err, sigverify.ErrPurpose) {
		t.Errorf("HMAC authorised: %v", err)
	}
	for _, st := range []sigverify.Status{sigverify.StatusRetired, sigverify.StatusRevoked} {
		k, priv := edKey(t, "trust.ed25519.1", st)
		if err := registryOf(t, k).Authorise(edSigned(t, sigverify.GrantV1, k.ID, priv, grantCanon)); !errors.Is(err, sigverify.ErrKeyStatus) {
			t.Errorf("%s key authorised: %v", st, err)
		}
	}
}

// INV-03, AGENT-22: a key of another identity (the receipt signer, the Record emitters) signs no grant, no confirmation request and no Decision Record, even over the right message.
func TestAGrantKindSignedByAnotherIdentityIsRefused(t *testing.T) {
	for _, id := range []string{"core-execution.ed25519.1", "core-outcome.ed25519.1", "core-trust.ed25519.1", "admin.ed25519.1"} {
		k, priv := edKey(t, id, sigverify.StatusActive)
		r := registryOf(t, k)
		for _, kind := range []sigverify.Kind{sigverify.GrantV1, sigverify.GrantV2, sigverify.ConfirmationRequestV1, sigverify.ApprovalEvidenceV1, sigverify.DecisionRecordV2, sigverify.DecisionRecordV3} {
			if err := r.Authorise(edSigned(t, kind, id, priv, grantCanon)); !errors.Is(err, sigverify.ErrIdentity) {
				t.Errorf("%s signed %s: got %v, want ErrIdentity", id, kind, err)
			}
		}
	}
}

// The other direction: the trust key signs no receipt, no verdict and no Record event, so a leaked grant key forges nothing of Execution's or Outcome's.
func TestTheTrustKeySignsNoReceiptVerdictOrRecordEvent(t *testing.T) {
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	r := registryOf(t, k)
	for _, kind := range []sigverify.Kind{sigverify.ReceiptV1, sigverify.OutcomeVerdictV1} {
		if err := r.Authorise(edSigned(t, kind, k.ID, priv, grantCanon)); !errors.Is(err, sigverify.ErrIdentity) {
			t.Errorf("trust signed %s: got %v, want ErrIdentity", kind, err)
		}
	}
}

// REQ-AUD-006: a Decision Record kind has the label of its version, and a v2 signature never verifies as v3.
func TestDecisionRecordKindsAreDomainSeparated(t *testing.T) {
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	r := registryOf(t, k)
	v3 := edSigned(t, sigverify.DecisionRecordV3, k.ID, priv, grantCanon)
	if err := r.Authorise(v3); err != nil {
		t.Fatalf("v3: %v", err)
	}
	asV2 := v3
	asV2.Kind = sigverify.DecisionRecordV2
	if err := r.Authorise(asV2); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("a v3 signature verified as v2: %v", err)
	}
	msg, err := sigverify.SigningMessage(sigverify.DecisionRecordV3, grantCanon)
	if err != nil || string(msg) != string(crypto.SigningMessage(crypto.DecisionRecordLabelV3, grantCanon)) {
		t.Errorf("the v3 message is not label, 0x00, canon: %v", err)
	}
}

// An unregistered or malformed key ID, and a signature over another tenant's body, fail closed through Authorise as they do through Verify.
func TestAuthoriseFailsClosed(t *testing.T) {
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	r := registryOf(t, k)
	s := edSigned(t, sigverify.GrantV1, k.ID, priv, grantCanon)
	other := s
	other.Tenant = "ten_other"
	unknown := s
	unknown.KeyID = "trust.ed25519.2"
	bad := s
	bad.Value = bad.Value[:126] + "00"
	for name, c := range map[string]struct {
		s    sigverify.Signed
		want error
	}{"tenant": {other, sigverify.ErrTenant}, "unknown key": {unknown, sigverify.ErrUnknownKey}, "bad signature": {bad, sigverify.ErrSignature}} {
		if err := r.Authorise(c.s); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	var nilReg *sigverify.Registry
	if err := nilReg.Authorise(s); err == nil {
		t.Error("a nil registry authorised")
	}
}

// TRU-15 (record-event.v4 minor 4.14): the approval evidence of a confirmation is its own kind under its own label, and only Trust's Ed25519 key signs it.
func TestApprovalEvidenceIsAKindOnlyTrustSigns(t *testing.T) {
	kind := sigverify.Kind("noema/confirmation-approval/v1")
	msg, err := sigverify.SigningMessage(kind, grantCanon)
	if err != nil || string(msg) != "noema/confirmation-approval/v1\x00"+string(grantCanon) {
		t.Fatalf("the signed message is %q, %v", msg, err)
	}
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	s := edSigned(t, kind, k.ID, priv, grantCanon)
	if err := registryOf(t, k).Authorise(s); err != nil {
		t.Errorf("Trust's own signature: %v", err)
	}
	s.Kind = sigverify.ConfirmationRequestV1
	if err := registryOf(t, k).Authorise(s); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("the same signature as a confirmation request: got %v, want ErrSignature", err)
	}
	o, opriv := edKey(t, "core-trust.ed25519.1", sigverify.StatusActive)
	if err := registryOf(t, o).Authorise(edSigned(t, kind, o.ID, opriv, grantCanon)); !errors.Is(err, sigverify.ErrIdentity) {
		t.Errorf("a Record emitter's key: got %v, want ErrIdentity", err)
	}
	h := sigverify.Key{ID: "trust.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: make([]byte, 32), Status: sigverify.StatusActive}
	if err := registryOf(t, h).Verify(sigverify.PurposeReplay, sigverify.Signed{Kind: kind, Tenant: "ten_demo", KeyID: h.ID, Value: "00", Canon: grantCanon}); !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Errorf("a shared secret: got %v, want ErrAlgorithm", err)
	}
}
