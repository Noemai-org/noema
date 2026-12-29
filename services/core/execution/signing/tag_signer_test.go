package signing_test

// SEC-21 (qualsig; A2390b, A2010; REQ-SEC-005, REQ-OPS-006; INV-03, INV-29, INV-34; SYNTHETIC keys, AGENT-25). The key-hiding Key is no longer a signer.Signer (SEC-21-2), so a ring gives a signer BOUND to
// one tag: Ring.SignerFor(tag). It signs only a message that begins with that tag, and only for the identity that owns the tag. These tests attack it with the wrong tag, the wrong identity, a raw message,
// a replay under another tag and a cancelled context.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

func qualDoc() map[string]any {
	return map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "connector_id": "conn-a"}
}

func TestARingGivesASignerBoundToTheQualificationTagThatSignsThroughSignWith(t *testing.T) {
	r := ringOf(t, "qualification", 1)
	s, err := r.SignerFor(signing.QualificationTag)
	if err != nil {
		t.Fatalf("SignerFor: %v", err)
	}
	if s.KeyID() != "qualification.ed25519.1" || s.Algorithm() != "ed25519" {
		t.Fatalf("key %q algorithm %q", s.KeyID(), s.Algorithm())
	}
	signed, err := signing.SignWith(context.Background(), s, signing.QualificationTag, qualDoc())
	if err != nil {
		t.Fatalf("SignWith: %v", err)
	}
	pub := r.PublicKeys()["qualification.ed25519.1"]
	if !signing.Verify(pub, signing.QualificationTag, signed.SignedJCS, signed.Value) {
		t.Fatal("the signature does not verify under the qualification tag")
	}
	if signing.Verify(pub, signing.ReceiptTag, signed.SignedJCS, signed.Value) {
		t.Fatal("a qualification signature verified as a receipt: a replay under another tag")
	}
}

func TestATagBoundSignerSignsNothingButItsOwnTag(t *testing.T) {
	s, err := ringOf(t, "qualification", 1).SignerFor(signing.QualificationTag)
	if err != nil {
		t.Fatal(err)
	}
	for name, msg := range map[string][]byte{
		"a raw message":            []byte("any bytes at all"),
		"an empty message":         {},
		"a nil message":            nil,
		"the receipt tag":          []byte(string(signing.ReceiptTag) + `{"a":1}`),
		"the verdict tag":          []byte(string(signing.OutcomeVerdictTag) + `{"a":1}`),
		"a Record event tag":       []byte(string(signing.RecordEventV6Tag) + `{"a":1}`),
		"the anchor correction":    []byte(string(signing.AnchorCorrectionTag) + `{"a":1}`),
		"the tag cut short":        []byte(strings.TrimSuffix(string(signing.QualificationTag), "\n") + `{"a":1}`),
		"the tag after a prefix":   []byte("x" + string(signing.QualificationTag) + `{"a":1}`),
		"only the tag, no payload": []byte(signing.QualificationTag),
	} {
		if sig, err := s.Sign(context.Background(), msg); err == nil || sig != "" {
			t.Errorf("%s: signed (%q, %v)", name, sig, err)
		}
	}
	if sig, err := s.Sign(context.Background(), []byte(string(signing.QualificationTag)+`{"a":1}`)); err != nil || len(sig) != 128 {
		t.Errorf("its own tag: %q, %v", sig, err)
	}
}

func TestATagBoundSignerIsRefusedForAnIdentityThatDoesNotOwnTheTag(t *testing.T) { // wrong identity
	for _, id := range []string{"core-execution", "core-outcome", "core-trust", "admin", "trust"} {
		if s, err := ringOf(t, id, 1).SignerFor(signing.QualificationTag); err == nil || s != nil {
			t.Errorf("%s was given a signer for the qualification tag", id)
		}
	}
	q := ringOf(t, "qualification", 1)
	for _, tag := range []signing.Tag{signing.ReceiptTag, signing.OutcomeVerdictTag, signing.ReceiptDigestTag, signing.OutcomeVerdictDigestTag} {
		if s, err := q.SignerFor(tag); err == nil || s != nil {
			t.Errorf("the qualification identity was given a signer for %q", tag)
		}
	}
	if s, err := q.SignerFor(signing.Tag("noema/not-a-tag/v1\n")); err == nil || s != nil {
		t.Error("an unknown tag was given a signer")
	}
	if s, err := q.SignerFor(signing.Tag("")); err == nil || s != nil {
		t.Error("an empty tag was given a signer")
	}
}

func TestATagBoundSignerUsesTheNewestKeyAndRefusesACancelledContext(t *testing.T) {
	r := ringOf(t, "qualification", 1, 2)
	s, err := r.SignerFor(signing.QualificationTag)
	if err != nil {
		t.Fatal(err)
	}
	if s.KeyID() != "qualification.ed25519.2" {
		t.Fatalf("the signer is under %s, not the newest key", s.KeyID())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if sig, err := s.Sign(ctx, []byte(string(signing.QualificationTag)+`{"a":1}`)); err == nil || sig != "" {
		t.Fatalf("a cancelled context signed: %q, %v", sig, err)
	}
}

func TestATagBoundSignerPrintsNoKeyMaterial(t *testing.T) {
	r := ringOf(t, "qualification", 1)
	s, err := r.SignerFor(signing.QualificationTag)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("SYNTHETIC seam qualification 1 (AGENT-25)"))
	seed := hex.EncodeToString(sum[:])
	for _, out := range []string{fmt.Sprintf("%v", s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s), fmt.Sprintf("%s", s)} {
		if strings.Contains(out, seed) || strings.Contains(strings.ToLower(out), "priv") {
			t.Errorf("the signer prints key material: %q", out)
		}
	}
}
