package approval_test

// TRU-RELEASE-2c, A2138 (4) (REQ-TRU-009, REQ-SEC-001; INV-12): an approval token from the identity provider may carry either signature form; both verify to the same approval with the same once-only id,
// which the answer's unique index spends (migration 0077), so the two spellings are one replay. SYNTHETIC.

import (
	"crypto/elliptic"
	"math/big"
	"reflect"
	"strings"
	"testing"
)

func approvalHighSTwin(t testing.TB, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	sig, err := b64d(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("signature: %v", err)
	}
	s := new(big.Int).SetBytes(sig[32:])
	new(big.Int).Sub(elliptic.P256().Params().N, s).FillBytes(sig[32:])
	return parts[0] + "." + parts[1] + "." + b64(sig)
}

func TestBothSpellingsOfAnApprovalTokenAreOneApprovalWithOneOnceOnlyID(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	tok := mint(t, key, goodHeader(), goodClaims())
	twin := approvalHighSTwin(t, tok)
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
	if !reflect.DeepEqual(a, b) || a.JTI == "" {
		t.Errorf("the two spellings differ: %+v and %+v", a, b)
	}
}

func TestAHighSTwinOfAnAlteredApprovalTokenIsStillRefused(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	tok := approvalHighSTwin(t, mint(t, key, goodHeader(), goodClaims()))
	parts := strings.Split(tok, ".")
	cb, _ := b64d(parts[1])
	forged := parts[0] + "." + b64([]byte(strings.Replace(string(cb), "apr_1", "apr_2", 1))) + "." + parts[2]
	if _, err := v.Verify(forged); err == nil {
		t.Fatal("a changed claim verified under a high-S signature")
	}
}
