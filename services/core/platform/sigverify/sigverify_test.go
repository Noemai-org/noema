// SEC-18 (P4; REQ-SEC-005, REQ-AUD-006; SoT §47.4, INV-03; SYNTHETIC keys, AGENT-25). Written before the verifier exists: the version- and
// algorithm-aware verifier of Record events and grants, and the replay of old HMAC-signed material, which it may verify read-only and never to authorise.
package sigverify_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// fixtureSecret is the SYNTHETIC key the frozen fixtures were signed with. It is derived, never stored.
func fixtureSecret() []byte {
	s := sha256.Sum256([]byte("SYNTHETIC test key for the sigverify HMAC replay fixture (AGENT-25)"))
	return s[:]
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hmacRegistry(t *testing.T) *sigverify.Registry {
	t.Helper()
	r, err := sigverify.NewRegistry([]sigverify.Key{
		{ID: "trust-2026-10", LegacyID: true, Algorithm: sigverify.HMACSHA256, Secret: fixtureSecret(), Status: sigverify.StatusRetired},
		{ID: "grant.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: fixtureSecret(), Status: sigverify.StatusRetired},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func edKey(t *testing.T, id string, status sigverify.Status) (sigverify.Key, ed25519.PrivateKey) {
	t.Helper()
	seed := sha256.Sum256([]byte("SYNTHETIC ed25519 seed for " + id + " (AGENT-25)"))
	priv := ed25519.NewKeyFromSeed(seed[:])
	return sigverify.Key{ID: id, Algorithm: sigverify.Ed25519, Public: priv.Public().(ed25519.PublicKey), Status: status}, priv
}

func edSigned(t *testing.T, kind sigverify.Kind, keyID string, priv ed25519.PrivateKey, canon []byte) sigverify.Signed {
	t.Helper()
	msg, err := sigverify.SigningMessage(kind, canon)
	if err != nil {
		t.Fatal(err)
	}
	return sigverify.Signed{Kind: kind, Tenant: "ten_demo", KeyID: keyID, Value: hex.EncodeToString(ed25519.Sign(priv, msg)), Canon: canon}
}

// REQ-SEC-005, REQ-AUD-006: material signed with HMAC before the migration still verifies, read-only, in replay and audit tooling.
func TestAnOldHMACSignedGrantReplays(t *testing.T) {
	r := hmacRegistry(t)
	for _, name := range []string{"grant_v1_hmac_legacy_key_id.json", "grant_v1_hmac_new_key_id.json"} {
		if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV1, "ten_demo", read(t, name)); err != nil {
			t.Errorf("%s did not replay: %v", name, err)
		}
	}
}

// SoT §47.4 (second addendum): HMAC never authorises or dispatches, even for a valid, unrevoked signature.
func TestHMACMaterialNeverAuthorises(t *testing.T) {
	r := hmacRegistry(t)
	err := r.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, "ten_demo", read(t, "grant_v1_hmac_new_key_id.json"))
	if !errors.Is(err, sigverify.ErrPurpose) {
		t.Fatalf("got %v, want ErrPurpose", err)
	}
}

func TestATamperedGrantIsRefusedInReplay(t *testing.T) {
	r := hmacRegistry(t)
	doc := strings.Replace(string(read(t, "grant_v1_hmac_new_key_id.json")), `"plan_step": 2`, `"plan_step": 3`, 1)
	if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV1, "ten_demo", []byte(doc)); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("got %v, want ErrSignature", err)
	}
}

// A grant is bound to its tenant: the tenant the caller expects must be the tenant the signed body names.
func TestTheTenantIsBound(t *testing.T) {
	r := hmacRegistry(t)
	if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV1, "ten_other", read(t, "grant_v1_hmac_new_key_id.json")); !errors.Is(err, sigverify.ErrTenant) {
		t.Fatalf("got %v, want ErrTenant", err)
	}
}

// The algorithm belongs to the key ID, never to the caller or the signature: a key ID that names one algorithm cannot be registered as another.
func TestTheAlgorithmIsPinnedPerKeyID(t *testing.T) {
	_, err := sigverify.NewRegistry([]sigverify.Key{{ID: "grant.hmac.1", Algorithm: sigverify.Ed25519, Public: make([]byte, 32), Status: sigverify.StatusActive}})
	if !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Fatalf("an hmac key ID registered as ed25519: got %v, want ErrAlgorithm", err)
	}
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	_, err = sigverify.NewRegistry([]sigverify.Key{{ID: "trust.ed25519.1", Algorithm: sigverify.HMACSHA256, Secret: fixtureSecret(), Status: sigverify.StatusActive}})
	if !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Fatalf("an ed25519 key ID registered as hmac: got %v, want ErrAlgorithm", err)
	}
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	// an HMAC-length signature presented under an Ed25519 key ID is a bad signature, not a second chance under another algorithm
	s := edSigned(t, sigverify.GrantV2, "trust.ed25519.1", priv, []byte(`{"tenant_id":"ten_demo"}`))
	s.Value = crypto.Sign(fixtureSecret(), []byte("x"))
	if err := r.Verify(sigverify.PurposeAuthorise, s); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("got %v, want ErrSignature", err)
	}
}

func TestKeyIDFormsAreChecked(t *testing.T) {
	for _, id := range []string{"x.none.1", "x.ed25519.01", "x.ed25519.0", ".ed25519.1", "X.ed25519.1", "x.ed25519.1.2", "trust-2026-10", ""} {
		_, err := sigverify.NewRegistry([]sigverify.Key{{ID: id, Algorithm: sigverify.Ed25519, Public: make([]byte, 32), Status: sigverify.StatusActive}})
		if !errors.Is(err, sigverify.ErrKeyID) && !errors.Is(err, sigverify.ErrAlgorithm) {
			t.Errorf("key ID %q was accepted: %v", id, err)
		}
	}
}

func TestARepeatedKeyIDIsRefused(t *testing.T) {
	k, _ := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	if _, err := sigverify.NewRegistry([]sigverify.Key{k, k}); !errors.Is(err, sigverify.ErrRegistry) {
		t.Fatalf("got %v, want ErrRegistry", err)
	}
}

// Which algorithms each kind may use is a table, not a caller's choice: receipts, verdicts and Record events are Ed25519 only.
func TestKindsAndAlgorithmsAreMatched(t *testing.T) {
	r := hmacRegistry(t)
	s := sigverify.Signed{Kind: sigverify.RecordEventV1, Tenant: "ten_demo", KeyID: "grant.hmac.1", Value: crypto.Sign(fixtureSecret(), []byte("x")), Canon: []byte(`{"tenant_id":"ten_demo"}`)}
	if err := r.Verify(sigverify.PurposeReplay, s); !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Fatalf("a Record event under an HMAC key: got %v, want ErrAlgorithm", err)
	}
}

// Domain separation: a signature over one kind never verifies as another, and the tags are the ones the signers use today.
func TestKindsAreDomainSeparated(t *testing.T) {
	k, priv := edKey(t, "core-execution.ed25519.1", sigverify.StatusActive)
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(`{"tenant_id":"ten_demo"}`)
	receipt := edSigned(t, sigverify.ReceiptV1, "core-execution.ed25519.1", priv, canon)
	if err := r.Verify(sigverify.PurposeAuthorise, receipt); err != nil {
		t.Fatalf("a receipt did not verify as a receipt: %v", err)
	}
	asEvent := receipt
	asEvent.Kind = sigverify.RecordEventV1
	if err := r.Verify(sigverify.PurposeAuthorise, asEvent); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("a receipt signature verified as a Record event: %v", err)
	}
}

// The tags are pinned here as the literal strings, and in execution/signing (sigverify_pins_test.go) to the signer's own constants: this package may not import execution (INV-01, the
// lint rule import-boundary reaches it through trust once trust imports this package).
func TestTheTagsAreThoseTheSignersUse(t *testing.T) {
	canon := []byte(`{"a":1}`)
	for kind, tag := range map[sigverify.Kind]string{
		sigverify.ReceiptV1: "noema/receipt/v1\n", sigverify.RecordEventV1: "noema/record-event/v1\n", sigverify.OutcomeVerdictV1: "noema/outcome-verdict/v1\n",
	} {
		got, err := sigverify.SigningMessage(kind, canon)
		if err != nil || string(got) != string(tag)+string(canon) {
			t.Errorf("%s: message %q (%v) is not the signer's tag and bytes", kind, got, err)
		}
	}
	for kind, label := range map[sigverify.Kind]string{
		sigverify.GrantV1: crypto.GrantLabel, sigverify.GrantV2: crypto.GrantLabelV2, sigverify.ConfirmationRequestV1: crypto.ConfirmationRequestLabel, sigverify.ApprovalEvidenceV1: crypto.ConfirmationApprovalLabel,
		sigverify.DecisionRecordV2: crypto.DecisionRecordLabelV2, sigverify.DecisionRecordV3: crypto.DecisionRecordLabelV3,
	} {
		got, err := sigverify.SigningMessage(kind, canon)
		if err != nil || string(got) != string(crypto.SigningMessage(label, canon)) {
			t.Errorf("%s: message %q (%v) is not the HMAC label message", kind, got, err)
		}
	}
	if _, err := sigverify.SigningMessage(sigverify.Kind("noema/unknown/v9"), canon); !errors.Is(err, sigverify.ErrKind) {
		t.Fatalf("an unknown kind: got %v, want ErrKind", err)
	}
}

// The verifier and the Record's own signer agree on a Record event.
func TestARecordEventSignedByTheSignerVerifies(t *testing.T) {
	k, priv := edKey(t, "core-execution.ed25519.1", sigverify.StatusActive)
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(`{"tenant_id":"ten_demo","seq":1}`)
	s := edSigned(t, sigverify.RecordEventV1, k.ID, priv, canon)
	// that the signer's own verifier accepts the same signature is pinned in execution/signing (sigverify_pins_test.go)
	if err := r.Verify(sigverify.PurposeAuthorise, s); err != nil {
		t.Fatal(err)
	}
	s.Tenant = "ten_other"
	if err := r.Verify(sigverify.PurposeAuthorise, s); !errors.Is(err, sigverify.ErrTenant) {
		t.Fatalf("got %v, want ErrTenant", err)
	}
}

// An archive of retired public keys keeps old Record events verifiable; a retired key signs nothing new.
func TestARetiredKeyVerifiesOldMaterialButNeverAuthorises(t *testing.T) {
	k, priv := edKey(t, "core-execution.ed25519.1", sigverify.StatusRetired)
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	s := edSigned(t, sigverify.RecordEventV1, k.ID, priv, []byte(`{"tenant_id":"ten_demo"}`))
	if err := r.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Fatalf("an old event under a retired key did not replay: %v", err)
	}
	if err := r.Verify(sigverify.PurposeAuthorise, s); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("got %v, want ErrKeyStatus", err)
	}
}

// A revoked key is untrusted from compromised_since: nothing at or after it verifies, and an event with no time is not given the benefit of the doubt.
func TestARevokedKeyIsUntrustedFromTheCompromise(t *testing.T) {
	k, priv := edKey(t, "core-execution.ed25519.1", sigverify.StatusRevoked)
	k.CompromisedSince = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	s := edSigned(t, sigverify.RecordEventV1, k.ID, priv, []byte(`{"tenant_id":"ten_demo"}`))
	s.At = k.CompromisedSince.Add(-time.Second)
	if err := r.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Fatalf("before the compromise: %v", err)
	}
	for name, at := range map[string]time.Time{"at": k.CompromisedSince, "after": k.CompromisedSince.Add(time.Hour), "no time": {}} {
		s.At = at
		if err := r.Verify(sigverify.PurposeReplay, s); !errors.Is(err, sigverify.ErrKeyStatus) {
			t.Errorf("%s the compromise: got %v, want ErrKeyStatus", name, err)
		}
	}
	if err := r.Verify(sigverify.PurposeAuthorise, s); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("authorising under a revoked key: got %v, want ErrKeyStatus", err)
	}
}

// Fail closed: an unknown key, an unknown purpose and a malformed signature are refusals, and a zero Signed verifies nothing.
func TestUnknownThingsAreRefused(t *testing.T) {
	k, priv := edKey(t, "trust.ed25519.1", sigverify.StatusActive)
	r, err := sigverify.NewRegistry([]sigverify.Key{k})
	if err != nil {
		t.Fatal(err)
	}
	s := edSigned(t, sigverify.GrantV2, k.ID, priv, []byte(`{"tenant_id":"ten_demo"}`))
	if err := r.Verify(sigverify.PurposeAuthorise, s); err != nil {
		t.Fatalf("control: %v", err)
	}
	unknown := s
	unknown.KeyID = "trust.ed25519.2"
	if err := r.Verify(sigverify.PurposeAuthorise, unknown); !errors.Is(err, sigverify.ErrUnknownKey) {
		t.Errorf("unknown key: got %v", err)
	}
	if err := r.Verify(sigverify.Purpose(0), s); !errors.Is(err, sigverify.ErrPurpose) {
		t.Errorf("no purpose: got %v", err)
	}
	short := s
	short.Value = s.Value[:100]
	if err := r.Verify(sigverify.PurposeAuthorise, short); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("short signature: got %v", err)
	}
	upper := s
	upper.Value = strings.ToUpper(s.Value)
	if err := r.Verify(sigverify.PurposeAuthorise, upper); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("upper-case signature: got %v", err)
	}
	if err := r.Verify(sigverify.PurposeAuthorise, sigverify.Signed{}); err == nil {
		t.Error("a zero Signed verified")
	}
	var nilReg *sigverify.Registry
	if err := nilReg.Verify(sigverify.PurposeAuthorise, s); err == nil {
		t.Error("a nil registry verified")
	}
}

// A small-order public key lets any message verify under Go's verifier; the registry refuses it (crypto.UsableEd25519PublicKey).
func TestASmallOrderPublicKeyIsRefused(t *testing.T) {
	identity := make([]byte, 32)
	identity[0] = 1 // the identity point
	_, err := sigverify.NewRegistry([]sigverify.Key{{ID: "trust.ed25519.1", Algorithm: sigverify.Ed25519, Public: identity, Status: sigverify.StatusActive}})
	if !errors.Is(err, sigverify.ErrRegistry) {
		t.Fatalf("got %v, want ErrRegistry", err)
	}
}

func TestAShortHMACSecretIsRefused(t *testing.T) {
	_, err := sigverify.NewRegistry([]sigverify.Key{{ID: "grant.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: []byte("short"), Status: sigverify.StatusRetired}})
	if !errors.Is(err, sigverify.ErrRegistry) {
		t.Fatalf("got %v, want ErrRegistry", err)
	}
}

// A document that carries no sig, or whose sig has no key ID, is refused before any algorithm is chosen.
func TestADocumentWithoutASignatureIsRefused(t *testing.T) {
	r := hmacRegistry(t)
	for _, doc := range []string{`{"tenant_id":"ten_demo"}`, `{"tenant_id":"ten_demo","sig":{"value":"00"}}`, `not json`} {
		if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV1, "ten_demo", []byte(doc)); err == nil {
			t.Errorf("%q verified", doc)
		}
	}
}

// A document that repeats a member name is refused: a decoder keeps the last member, a signer may have signed the first.
func TestARepeatedMemberIsRefused(t *testing.T) {
	r := hmacRegistry(t)
	good := string(read(t, "grant_v1_hmac_new_key_id.json"))
	for name, doc := range map[string]string{
		"top level": strings.Replace(good, `"plan_step": 2,`, `"plan_step": 2, "plan_step": 3,`, 1),
		"nested":    strings.Replace(good, `"version_token": "v_17"`, `"version_token": "v_17", "version_token": "v_18"`, 1),
		"trailing":  good + `{}`,
	} {
		if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV1, "ten_demo", []byte(doc)); !errors.Is(err, sigverify.ErrSignature) {
			t.Errorf("%s: got %v, want ErrSignature", name, err)
		}
	}
}

// A kind that is not self-signed cannot be verified as a document, and an unknown kind is refused before any key is read.
func TestOnlySelfSignedKindsVerifyAsDocuments(t *testing.T) {
	r := hmacRegistry(t)
	doc := read(t, "grant_v1_hmac_new_key_id.json")
	for _, kind := range []sigverify.Kind{sigverify.RecordEventV1, sigverify.ReceiptV1, sigverify.Kind("noema/unknown/v9"), ""} {
		if err := r.VerifyDocument(sigverify.PurposeReplay, kind, "ten_demo", doc); !errors.Is(err, sigverify.ErrKind) {
			t.Errorf("%q: got %v, want ErrKind", kind, err)
		}
	}
}

// A grant of one version never verifies as another: the version is part of the signed message.
func TestAGrantV1SignatureIsNotAGrantV2Signature(t *testing.T) {
	r := hmacRegistry(t)
	if err := r.VerifyDocument(sigverify.PurposeReplay, sigverify.GrantV2, "ten_demo", read(t, "grant_v1_hmac_new_key_id.json")); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("got %v, want ErrSignature", err)
	}
}
