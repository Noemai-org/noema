package sigverify_test

// SEC-24 step 2 (A2016; REQ-SEC-005; SoT §47.4; INV-03; SYNTHETIC keys, AGENT-25): the digest form. An object a contract can make larger than a key service accepts is signed as its label (with the digest
// suffix), a 0x00 byte and the 32-byte SHA-256 of its canonical bytes: a fixed-size message. Old signatures still verify under the old kinds; the two forms never verify as each other.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

func canonFor(tenant string, pad int) []byte {
	return []byte(`{"pad":"` + string(bytes.Repeat([]byte("x"), pad)) + `","tenant_id":"` + tenant + `"}`)
}

func TestTheDigestMessageIsFixedSizeAndCoversTheDigestOfTheBody(t *testing.T) {
	small, huge := canonFor("ten_aa", 10), canonFor("ten_aa", 1<<20)
	a, b := crypto.DigestSigningMessage(crypto.GrantLabelV2, small), crypto.DigestSigningMessage(crypto.GrantLabelV2, huge)
	if len(a) != len(b) {
		t.Fatalf("the message size depends on the body: %d and %d", len(a), len(b))
	}
	sum := sha256.Sum256(huge)
	want := append(append([]byte(crypto.GrantLabelV2+crypto.DigestLabelSuffix), 0), sum[:]...)
	if !bytes.Equal(b, want) {
		t.Fatal("the digest message is not label+suffix, 0x00, SHA-256(canon)")
	}
	if bytes.Equal(a, crypto.SigningMessage(crypto.GrantLabelV2, small)) {
		t.Fatal("the digest form equals the full form")
	}
}

func TestADigestFormSignatureVerifiesOnlyAsItsOwnKind(t *testing.T) {
	r := sigtest.NewRing(t, "digest", "trust.ed25519.1")
	reg := r.Registry(t, nil)
	canon := canonFor("ten_aa", 100000)
	msg, err := sigverify.SigningMessage(sigverify.GrantV2Digest, canon)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := r.SignWith("trust.ed25519.1", msg)
	if err != nil {
		t.Fatal(err)
	}
	s := sigverify.Signed{Kind: sigverify.GrantV2Digest, Tenant: "ten_aa", KeyID: "trust.ed25519.1", Value: sig, Canon: canon}
	if err := reg.Verify(sigverify.PurposeAuthorise, s); err != nil {
		t.Fatalf("a digest-form grant does not verify: %v", err)
	}
	for _, other := range []sigverify.Kind{sigverify.GrantV2, sigverify.GrantV1, sigverify.GrantV1Digest, sigverify.ConfirmationRequestV1Digest} {
		o := s
		o.Kind = other
		if err := reg.Verify(sigverify.PurposeAuthorise, o); !errors.Is(err, sigverify.ErrSignature) {
			t.Errorf("a digest-form v2 signature verified as %s (err=%v)", other, err)
		}
	}
	tampered := s
	tampered.Canon = canonFor("ten_aa", 100001)
	if err := reg.Verify(sigverify.PurposeAuthorise, tampered); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("a tampered body verified under the digest form: %v", err)
	}
}

func TestAFullFormSignatureStillVerifiesAfterTheDigestFormExists(t *testing.T) {
	r := sigtest.NewRing(t, "digest", "trust.ed25519.1")
	reg := r.Registry(t, nil)
	canon := canonFor("ten_aa", 50)
	msg, _ := sigverify.SigningMessage(sigverify.GrantV2, canon)
	sig, _ := r.SignWith("trust.ed25519.1", msg)
	if err := reg.Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: sigverify.GrantV2, Tenant: "ten_aa", KeyID: "trust.ed25519.1", Value: sig, Canon: canon}); err != nil {
		t.Fatalf("an old full-form signature no longer verifies: %v", err)
	}
	if err := reg.Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: sigverify.GrantV2Digest, Tenant: "ten_aa", KeyID: "trust.ed25519.1", Value: sig, Canon: canon}); err == nil {
		t.Fatal("an old full-form signature verified as the digest form")
	}
}

// A digest kind keeps the kind's identity rule: only Trust signs a grant, only Execution a receipt, only Outcome a verdict.
func TestADigestKindKeepsItsIdentityRule(t *testing.T) {
	r := sigtest.NewRing(t, "digest", "core-execution.ed25519.1")
	reg := r.Registry(t, nil)
	canon := canonFor("ten_aa", 10)
	for _, k := range []sigverify.Kind{sigverify.GrantV2Digest, sigverify.OutcomeVerdictV1Digest} {
		msg, _ := sigverify.SigningMessage(k, canon)
		sig, _ := r.SignWith("core-execution.ed25519.1", msg)
		if err := reg.Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: k, Tenant: "ten_aa", KeyID: "core-execution.ed25519.1", Value: sig, Canon: canon}); !errors.Is(err, sigverify.ErrIdentity) {
			t.Errorf("%s: another identity's key signed it (err=%v)", k, err)
		}
	}
	msg, _ := sigverify.SigningMessage(sigverify.ReceiptV1Digest, canon)
	sig, _ := r.SignWith("core-execution.ed25519.1", msg)
	if err := reg.Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: sigverify.ReceiptV1Digest, Tenant: "ten_aa", KeyID: "core-execution.ed25519.1", Value: sig, Canon: canon}); err != nil {
		t.Errorf("Execution's own digest-form receipt: %v", err)
	}
}

// The exact bytes of each digest message, written out independently of the code that builds them: the label, the suffix, a 0x00 byte (a line feed for a receipt and a verdict, which are tagged) and the
// SHA-256 of the canonical bytes. A change to a label, the suffix or the separator fails here.
func TestTheDigestMessagesAreExactlyTheirSpecification(t *testing.T) {
	canon := []byte(`{"tenant_id":"ten_aa"}`)
	sum := sha256.Sum256(canon)
	want := map[sigverify.Kind][]byte{
		sigverify.GrantV1Digest:               append([]byte("noema/decision-grant/v1+sha256\x00"), sum[:]...),
		sigverify.GrantV2Digest:               append([]byte("noema/decision-grant/v2+sha256\x00"), sum[:]...),
		sigverify.ConfirmationRequestV1Digest: append([]byte("noema/confirmation-request/v1+sha256\x00"), sum[:]...),
		sigverify.DecisionRecordV2Digest:      append([]byte("noema/decision-record/v2+sha256\x00"), sum[:]...),
		sigverify.DecisionRecordV3Digest:      append([]byte("noema/decision-record/v3+sha256\x00"), sum[:]...),
		sigverify.ReceiptV1Digest:             append([]byte("noema/receipt/v1+sha256\n"), sum[:]...),
		sigverify.OutcomeVerdictV1Digest:      append([]byte("noema/outcome-verdict/v1+sha256\n"), sum[:]...),
	}
	for k, w := range want {
		got, err := sigverify.SigningMessage(k, canon)
		if err != nil || !bytes.Equal(got, w) {
			t.Errorf("%s: message %q, want %q (%v)", k, got, w, err)
		}
	}
}
