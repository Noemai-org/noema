package sigtest_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// The ring signs under its first key and the registry it makes verifies that signature, and only under the key that made it.
func TestTheRingSignsAndTheRegistryVerifies(t *testing.T) {
	r := sigtest.NewRing(t, "a", "trust.ed25519.1", "trust.ed25519.2")
	if r.KeyID() != "trust.ed25519.1" || r.Algorithm() != "ed25519" {
		t.Fatalf("%q %q", r.KeyID(), r.Algorithm())
	}
	sig, err := r.Sign(context.Background(), []byte("m"))
	raw, _ := hex.DecodeString(sig)
	if err != nil || !ed25519.Verify(r.Public("trust.ed25519.1"), []byte("m"), raw) || ed25519.Verify(r.Public("trust.ed25519.2"), []byte("m"), raw) {
		t.Fatal("the signature is not the first key's")
	}
	if _, err := r.SignWith("trust.ed25519.9", nil); err == nil {
		t.Fatal("an unknown key signed")
	}
	other := sigtest.NewRing(t, "b", "trust.ed25519.1")
	if string(other.Public("trust.ed25519.1")) == string(r.Public("trust.ed25519.1")) {
		t.Fatal("two labels share a key")
	}
	reg := r.Registry(t, map[string]sigverify.Status{"trust.ed25519.2": sigverify.StatusRetired})
	canon := []byte(`{"tenant_id":"ten_demo"}`)
	msg, _ := sigverify.SigningMessage(sigverify.GrantV1, canon)
	s, _ := r.SignWith("trust.ed25519.2", msg)
	if err := reg.Authorise(sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_demo", KeyID: "trust.ed25519.2", Value: s, Canon: canon}); err == nil {
		t.Fatal("a retired key authorised")
	}
}
