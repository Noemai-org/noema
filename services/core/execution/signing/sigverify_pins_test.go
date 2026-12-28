package signing_test

// SEC-20 (P2 slice 2; REQ-AUD-006, REQ-SEC-005; SoT §47.4; SYNTHETIC keys, AGENT-25). The version-aware verifier (platform/sigverify) may not import execution, so its pin to this
// package's tags lives here, in the package that may import it: the verifier's message for each Execution and Outcome kind is this package's tag followed by the canonical bytes, and
// a signature made by this package's ring verifies through the registry under the kind that names it.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

func TestTheVerifierUsesTheSignersTags(t *testing.T) {
	canon := []byte(`{"a":1}`)
	for kind, tag := range map[sigverify.Kind]signing.Tag{
		sigverify.ReceiptV1: signing.ReceiptTag, sigverify.RecordEventV1: signing.RecordEventTag, sigverify.OutcomeVerdictV1: signing.OutcomeVerdictTag,
	} {
		got, err := sigverify.SigningMessage(kind, canon)
		if err != nil || string(got) != string(tag)+string(canon) {
			t.Errorf("%s: message %q (%v) is not the signer's tag and bytes", kind, got, err)
		}
	}
}

func TestARecordEventThisRingSignsVerifiesThroughTheRegistry(t *testing.T) {
	seed := sha256.Sum256([]byte("SYNTHETIC sigverify pin seed (AGENT-25)"))
	pub := ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey)
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "core-execution.ed25519.1", Algorithm: sigverify.Ed25519, Public: pub, Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(`{"tenant_id":"ten_demo","seq":1}`)
	sig := signHex(seed[:], append([]byte(signing.RecordEventTag), canon...))
	if !signing.Verify(pub, signing.RecordEventTag, canon, sig) {
		t.Fatal("the signer's own verifier does not accept the signature this test made")
	}
	s := sigverify.Signed{Kind: sigverify.RecordEventV1, Tenant: "ten_demo", KeyID: "core-execution.ed25519.1", Value: sig, Canon: canon}
	if err := reg.Authorise(s); err != nil {
		t.Fatal(err)
	}
}

func signHex(seed, msg []byte) string {
	const hexdigits = "0123456789abcdef"
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), msg)
	out := make([]byte, 0, 2*len(sig))
	for _, b := range sig {
		out = append(out, hexdigits[b>>4], hexdigits[b&15])
	}
	return string(out)
}
