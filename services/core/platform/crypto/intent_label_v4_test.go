package crypto_test

// CON-09 (ruling A889, A919; REQ-TRU-008, INV-03, INV-12; AGENT-15; SR's finding on noema#1163): intent-object.v4 signs under its own domain label, in the form of the
// decision-record label, with its own signing-message function, and a signature made under one object label never verifies under another. All values are SYNTHETIC.

import (
	"bytes"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func TestIntentObjectV4LabelIsItsOwnAndInTheFormOfTheDecisionRecordLabel(t *testing.T) {
	if crypto.IntentObjectLabelV4 != "noema/intent-object/v4" {
		t.Fatalf("the intent-object v4 label is %q", crypto.IntentObjectLabelV4)
	}
	for _, other := range []string{crypto.GrantLabel, crypto.GrantLabelV2, crypto.ConfirmationRequestLabel, "noema/decision-record/v2", "noema/decision-record/v3"} {
		if crypto.IntentObjectLabelV4 == other {
			t.Fatalf("the intent-object v4 label equals %q", other)
		}
	}
}

func TestIntentObjectV4SigningMessageIsLabelZeroByteThenTheCanonicalBytes(t *testing.T) {
	canon := []byte(`{"synthetic":"intent"}`)
	want := append(append([]byte(crypto.IntentObjectLabelV4), 0x00), canon...)
	if got := crypto.IntentObjectV4SigningMessage(canon); !bytes.Equal(got, want) {
		t.Fatalf("v4 message %q, want %q", got, want)
	}
}

func TestASignatureUnderOneObjectLabelNeverVerifiesUnderAnother(t *testing.T) {
	canon := []byte(`{"synthetic":"same bytes under every label"}`)
	ring := crypto.NewKeyRing(map[string][]byte{"k1": []byte("synthetic-test-key-not-a-secret-0001")})
	messages := map[string][]byte{
		"intent-object/v4":     crypto.IntentObjectV4SigningMessage(canon),
		"decision-grant/v1":    crypto.GrantSigningMessage(canon),
		"decision-grant/v2":    crypto.GrantV2SigningMessage(canon),
		"confirmation-request": crypto.ConfirmationRequestSigningMessage(canon),
		"decision-record/v2":   crypto.SigningMessage("noema/decision-record/v2", canon),
		"bare JCS, no label":   canon,
	}
	for signedAs, msg := range messages {
		sig, err := ring.SignWith("k1", msg)
		if err != nil {
			t.Fatalf("sign as %s: %v", signedAs, err)
		}
		for verifiedAs, other := range messages {
			if got, want := ring.VerifyWith("k1", other, sig), signedAs == verifiedAs; got != want {
				t.Fatalf("signed as %s, verified as %s: %v, want %v", signedAs, verifiedAs, got, want)
			}
		}
	}
}
