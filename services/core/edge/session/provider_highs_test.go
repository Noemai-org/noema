package session_test

// TRU-RELEASE-2c, A2138 (4) (REQ-SEC-001, REQ-SEC-002; INV-12): a token from the identity provider may carry either signature form, low-S or high-S, and both are the same session. An agent's token, which a
// proposal signature binds by its hash, stays strict low-S. SYNTHETIC keys and tokens, made in the test.

import (
	"crypto/elliptic"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
)

// highSTwin is the token with the other spelling of the same signature: s replaced by N-s. Both verify under ECDSA.
func highSTwin(t testing.TB, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	sig, err := b64d(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("the token's signature: %v", err)
	}
	s := new(big.Int).SetBytes(sig[32:])
	new(big.Int).Sub(elliptic.P256().Params().N, s).FillBytes(sig[32:])
	return parts[0] + "." + parts[1] + "." + b64(sig)
}

func TestBothSpellingsOfAProviderTokenAreTheSameSession(t *testing.T) { // A2138 (4), INV-12
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	tok := mint(t, k.priv, goodHeader(), goodClaims(epoch))
	twin := highSTwin(t, tok)
	if twin == tok {
		t.Fatal("the twin is the token")
	}
	a, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("the low-S token: %v", err)
	}
	b, err := v.Verify(twin)
	if err != nil {
		t.Fatalf("the high-S twin of a provider token was refused: %v", err)
	}
	if a != b {
		t.Errorf("the two spellings are two sessions: %+v and %+v", a, b)
	}
}

func TestAHighSTwinOfAnAlteredProviderTokenIsStillRefused(t *testing.T) { // the relaxation changes the form check only: the signature must still verify
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	tok := mint(t, k.priv, goodHeader(), goodClaims(epoch))
	twin := highSTwin(t, tok)
	parts := strings.Split(twin, ".")
	cb, _ := b64d(parts[1])
	forged := parts[0] + "." + b64([]byte(strings.Replace(string(cb), "cust_1", "cust_2", 1))) + "." + parts[2]
	if _, err := v.Verify(forged); err == nil {
		t.Fatal("a changed claim verified under a high-S signature")
	}
	// a signature of the other key, in the high form
	other := highSTwin(t, mint(t, k.other, goodHeader(), goodClaims(epoch)))
	if _, err := v.Verify(other); err == nil {
		t.Fatal("a token of another key verified")
	}
}

func TestAnAgentTokenStaysStrictLowS(t *testing.T) { // A2138 (4): only the provider path is relaxed
	i := newAgentIssuer(t)
	v := agentVerifier(t, i)
	tok := i.sign(t, agentHeader, agentClaims(nil))
	if _, err := v.VerifyAgent(tok); err != nil {
		t.Fatalf("the low-S agent token: %v", err)
	}
	if _, err := v.VerifyAgent(highSTwin(t, tok)); err == nil {
		t.Fatal("the high-S twin of an agent token was accepted")
	}
}

func b64d(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
