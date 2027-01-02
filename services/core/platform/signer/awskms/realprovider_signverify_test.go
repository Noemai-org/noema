//go:build realprovider

package awskms_test

// SEC-24 (A2402; REQ-SEC-005, REQ-AUD-006): the sign-and-verify check of the throwaway AWS account. That account holds ONE KMS key and ONE IAM user that may only Sign and Verify (and read the
// key's public half), so it cannot run the rotation drill of TestRealProviderDrill (which creates keys). This test signs a SYNTHETIC message with the one key, verifies the signature with the pinned
// public key, and checks that a changed message and a changed signature are refused. Like the drill it never skips and never passes without the account: a missing input is NOT RUN.
//
// RealTenant is false here on purpose: the throwaway account signs with an IAM user's long-lived key (A2402), which a real tenant refuses; the settings must still carry the label NONPRODUCTION-TEST.
//
// Inputs: NOEMA_KMS_SETTINGS (settings labelled NONPRODUCTION-TEST with the one key and one identity), NOEMA_KMS_DRILL_KEY_ID (the key ID in the settings), NOEMA_KMS_PUBLIC_KEY_HEX (its Ed25519
// public key, 64 hex characters: a public value, not a secret).

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
)

func TestRealProviderSignVerify(t *testing.T) {
	settingsPath, keyID, pubHex := need(t, "NOEMA_KMS_SETTINGS"), need(t, "NOEMA_KMS_DRILL_KEY_ID"), need(t, "NOEMA_KMS_PUBLIC_KEY_HEX")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("NOT RUN: the settings file cannot be read")
	}
	s, err := awskms.LoadSettings(raw)
	if err != nil {
		t.Fatalf("NOT RUN: the settings are not valid: %v", err)
	}
	if s.Label != nonProductionLabel {
		t.Fatalf("NOT RUN: the settings are not labelled %s", nonProductionLabel)
	}
	pub, err := hex.DecodeString(pubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("NOT RUN: NOEMA_KMS_PUBLIC_KEY_HEX is not an Ed25519 public key in hex")
	}
	sg, err := s.NewSigner(keyID, ed25519.PublicKey(pub), awskms.SignerDeps{Clock: clock.System{}, RealTenant: false})
	if err != nil {
		t.Fatalf("NOT RUN: the signer cannot be built: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	msg := []byte("SYNTHETIC noema sign-verify check A2402")
	sig, err := sg.Sign(ctx, msg)
	if err != nil {
		t.Fatalf("the key did not sign: %v", err)
	}
	sb, err := hex.DecodeString(sig)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(pub), msg, sb) {
		t.Fatal("the signature does not verify under the pinned public key")
	}
	if ed25519.Verify(ed25519.PublicKey(pub), append([]byte("x"), msg...), sb) {
		t.Fatal("a signature verified over a changed message")
	}
	flipped := append([]byte(nil), sb...)
	flipped[0] ^= 0x01
	if ed25519.Verify(ed25519.PublicKey(pub), msg, flipped) {
		t.Fatal("a changed signature verified")
	}
	t.Logf("KMS SIGN-VERIFY key=%s result=PASS signatures=1 refused_changes=2", keyID)
}
