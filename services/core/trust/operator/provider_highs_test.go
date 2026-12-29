package operator_test

// TRU-RELEASE-2c, A2138 (4) (REQ-TRU-017, REQ-SEC-001; INV-12): an operator token from the identity provider may carry either signature form; both are the same token: the same operator, the same
// action and the same once-only id, which is what the single-use check is keyed on (never the signature bytes). SYNTHETIC.

import (
	"crypto/elliptic"
	"encoding/base64"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func operatorHighSTwin(t testing.TB, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	sig := mustB64(t, parts[2])
	s := new(big.Int).SetBytes(sig[32:])
	new(big.Int).Sub(elliptic.P256().Params().N, s).FillBytes(sig[32:])
	return parts[0] + "." + parts[1] + "." + b64(sig)
}

func TestBothSpellingsOfAnOperatorTokenAreOneTokenWithOneOnceOnlyID(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	tok := mint(t, key, goodHeader(), goodClaims(t))
	twin := operatorHighSTwin(t, tok)
	if twin == tok {
		t.Fatal("the twin is the token")
	}
	a, err := v.Verify(tok, tenant, request())
	if err != nil {
		t.Fatalf("the low-S token: %v", err)
	}
	b, err := v.Verify(twin, tenant, request())
	if err != nil {
		t.Fatalf("the high-S twin of a provider token was refused: %v", err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("the two spellings differ: %+v and %+v", a, b)
	}
	if a.Operator.TokenID == "" || a.Operator.TokenID != b.Operator.TokenID {
		t.Errorf("the once-only id is not the token's id: %q and %q", a.Operator.TokenID, b.Operator.TokenID)
	}
}

func TestAHighSTwinOfAnAlteredOperatorTokenIsStillRefused(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	cl := goodClaims(t)
	tok := mint(t, key, goodHeader(), cl)
	parts := strings.Split(operatorHighSTwin(t, tok), ".")
	cb := mustB64(t, parts[1])
	forged := parts[0] + "." + b64([]byte(strings.Replace(string(cb), "mode.change", "mode.chang_", 1))) + "." + parts[2]
	if _, err := v.Verify(forged, tenant, request()); err == nil {
		t.Fatal("a changed claim verified under a high-S signature")
	}
	if _, err := v.Verify(operatorHighSTwin(t, mint(t, newKey(t), goodHeader(), cl)), tenant, request()); err == nil {
		t.Fatal("a token of another key verified")
	}
}

func mustB64(t testing.TB, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) < 2 {
		t.Fatalf("segment: %v", err)
	}
	return b
}

// A2138 (4): nothing may key replay protection on signature bytes. The store spends what the verifier hands it, and the verifier hands it no signature, token text or hash of either: the members
// of modes.Operator are exactly these, and TokenID is the claim `jti`. A new member that carries the token fails here and needs a ruling.
func TestTheOperatorTheStoreSpendsCarriesNoSignatureBytes(t *testing.T) {
	want := map[string]bool{"PrincipalID": true, "TenantID": true, "Permissions": true, "Assurance": true, "TokenID": true}
	typ := reflect.TypeOf(modes.Operator{})
	for i := 0; i < typ.NumField(); i++ {
		if !want[typ.Field(i).Name] {
			t.Errorf("modes.Operator has a member %q that this test does not know: replay protection must key on the token id", typ.Field(i).Name)
		}
		delete(want, typ.Field(i).Name)
	}
	for name := range want {
		t.Errorf("modes.Operator lost its member %q", name)
	}
}
