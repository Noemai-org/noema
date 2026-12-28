package crypto_test

// CON-09 (ruling A889; REQ-TRU-008, INV-03; AGENT-15): decision-grant.v2 signs under its own domain label, in the form of the label of v1, and a signature made under one grant
// label does not verify under the other. All values are SYNTHETIC.

import (
	"bytes"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func TestGrantV2LabelIsItsOwnAndInTheFormOfV1(t *testing.T) {
	if crypto.GrantLabelV2 != "noema/decision-grant/v2" {
		t.Fatalf("the v2 grant label is %q", crypto.GrantLabelV2)
	}
	if crypto.GrantLabelV2 == crypto.GrantLabel || crypto.GrantLabel != "noema/decision-grant/v1" {
		t.Fatalf("v1 label %q and v2 label %q must differ and v1 must not move", crypto.GrantLabel, crypto.GrantLabelV2)
	}
}

func TestGrantV2SigningMessageIsLabelZeroByteThenTheCanonicalBytes(t *testing.T) {
	canon := []byte(`{"synthetic":"grant"}`)
	want := append(append([]byte(crypto.GrantLabelV2), 0x00), canon...)
	if got := crypto.GrantV2SigningMessage(canon); !bytes.Equal(got, want) {
		t.Fatalf("v2 message %q, want %q", got, want)
	}
	if bytes.Equal(crypto.GrantV2SigningMessage(canon), crypto.GrantSigningMessage(canon)) {
		t.Fatal("a v1 and a v2 grant over the same bytes must not share a signing message")
	}
}
