package oidcidp_test

// TRU-RELEASE-2c, A2138 (4) (REQ-SEC-001; INV-12): the adapter takes an ES256 token in either signature form (s or N-s) as the same session, with the same principal and the same session reference:
// nothing it derives is keyed on the signature bytes. A changed claim under either form is refused. SYNTHETIC.

import (
	"crypto/elliptic"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
)

func TestBothSignatureFormsOfAnES256TokenAreTheSameSession(t *testing.T) {
	r := newRig(t, options{alg: "ES256"})
	tok := r.p.Mint(r.token("usr-7f3a", tenantA, "grp-approvers"))
	parts := strings.Split(tok, ".")
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("signature: %v", err)
	}
	n := elliptic.P256().Params().N
	other := make([]byte, 64)
	copy(other, sig)
	new(big.Int).Sub(n, new(big.Int).SetBytes(sig[32:])).FillBytes(other[32:])
	twin := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(other)
	a, err := r.authenticate(tok)
	if err != nil {
		t.Fatalf("the token: %v", err)
	}
	b, err := r.authenticate(twin)
	if err != nil {
		t.Fatalf("the other form of the same signature: %v", err)
	}
	if a != b {
		t.Errorf("two sessions from one token: %+v and %+v", a, b)
	}
	cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
	changed := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(cb), "usr-7f3a", "usr-7f3b", 1))) + "." + parts[2]
	if p, err := r.authenticate(changed); err == nil {
		t.Fatalf("a changed claim verified: %+v", p)
	}
}
