package approval_test

// TRU-15 (N2; REQ-TRU-009; INV-12, INV-25, AGENT-15; A828.4, A832): Trust verifies the approval token itself. The token is a separate ES256 token whose audience is `approver`; agent credentials never
// receive one, and a session token is not one. Trust reads the approver, the tenant, the decision, the packet hash, the binding hash, the login time, the factors and the once-only id from the verified
// token and from nothing else. Keys and tokens are SYNTHETIC, made in the test. The claim names are a proposal to IL, who issues the bench token (A828.4); they follow the fields of confirm.VerifiedApproval.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/approval"
)

const (
	issuer   = "x-issuer"
	kid      = "k1"
	lifetime = 5 * time.Minute
	skew     = 30 * time.Second
)

var epoch = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func goodClaims() map[string]any {
	return map[string]any{
		"iss": issuer, "aud": "approver", "sub": "apr_1", "tenant_id": "ten_a", "jti": "jti_1",
		"iat": epoch.Unix(), "exp": epoch.Add(lifetime).Unix(), "auth_time": epoch.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"},
		"binding_hash": "sha256:aa", "decision_id": "dec_1", "packet_hash": "sha256:bb",
	}
}

func goodHeader() map[string]any { return map[string]any{"alg": "ES256", "kid": kid, "typ": "JWT"} }

func lowS(s *big.Int) *big.Int {
	n := elliptic.P256().Params().N
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		return new(big.Int).Sub(n, s)
	}
	return s
}

func mint(t *testing.T, key *ecdsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	signing := b64(hb) + "." + b64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	s = lowS(s)
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + b64(sig)
}

func verifier(t *testing.T, key *ecdsa.PrivateKey) *approval.Verifier {
	t.Helper()
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Clock: clock.NewManual(epoch)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAGoodTokenGivesTheVerifiedApprovalAndNothingElseDoes(t *testing.T) { // REQ-TRU-009, INV-12
	key := newKey(t)
	ap, err := verifier(t, key).Verify(mint(t, key, goodHeader(), goodClaims()))
	if err != nil {
		t.Fatal(err)
	}
	if ap.SubjectID != "apr_1" || ap.TenantID != "ten_a" || ap.JTI != "jti_1" || ap.BindingHash != "sha256:aa" || ap.DecisionID != "dec_1" || ap.PacketHash != "sha256:bb" ||
		!ap.AuthTime.Equal(epoch.Add(-time.Minute)) || len(ap.AMR) != 2 || ap.AMR[0] != "pwd" || ap.AMR[1] != "hwk" {
		t.Fatalf("%+v", ap)
	}
}

func TestEveryRefusalIsOneErrorSoACallerLearnsNothingAboutWhichCheckFailed(t *testing.T) { // REQ-SEC-001 pattern
	key, other := newKey(t), newKey(t)
	with := func(k string, v any) map[string]any { c := goodClaims(); c[k] = v; return c }
	without := func(k string) map[string]any { c := goodClaims(); delete(c, k); return c }
	hdr := func(k string, v any) map[string]any { h := goodHeader(); h[k] = v; return h }
	cases := map[string]string{
		"a session token's audience":       mint(t, key, goodHeader(), with("aud", "noema-core")),
		"no audience":                      mint(t, key, goodHeader(), without("aud")),
		"an audience list":                 mint(t, key, goodHeader(), with("aud", []string{"approver"})),
		"another issuer":                   mint(t, key, goodHeader(), with("iss", "other")),
		"a key the verifier does not hold": mint(t, other, goodHeader(), goodClaims()),
		"an unknown kid":                   mint(t, key, hdr("kid", "k2"), goodClaims()),
		"the none algorithm":               mint(t, key, hdr("alg", "none"), goodClaims()),
		"an HMAC algorithm":                mint(t, key, hdr("alg", "HS256"), goodClaims()),
		"a header that names its key":      mint(t, key, hdr("jwk", map[string]any{}), goodClaims()),
		"expired":                          mint(t, key, goodHeader(), with("exp", epoch.Add(-time.Hour).Unix())),
		"expired beyond the skew":          mint(t, key, goodHeader(), with("exp", epoch.Add(-skew-time.Second).Unix())),
		"issued in the future":             mint(t, key, goodHeader(), with("iat", epoch.Add(time.Hour).Unix())),
		"a lifetime above the maximum":     mint(t, key, goodHeader(), with("exp", epoch.Add(lifetime+time.Hour).Unix())),
		"an exp not after iat":             mint(t, key, goodHeader(), with("exp", epoch.Unix())),
		"no jti":                           mint(t, key, goodHeader(), without("jti")),
		"an empty jti":                     mint(t, key, goodHeader(), with("jti", "")),
		"a jti with a space":               mint(t, key, goodHeader(), with("jti", "apr 1")), // the database column has the same rule (migration confirmation_answer_approval_jti)
		"a jti with a line break":          mint(t, key, goodHeader(), with("jti", "apr_1\n")),
		"a jti longer than the column":     mint(t, key, goodHeader(), with("jti", strings.Repeat("a", 129))),
		"no sub":                           mint(t, key, goodHeader(), without("sub")),
		"no tenant":                        mint(t, key, goodHeader(), without("tenant_id")),
		"no binding hash":                  mint(t, key, goodHeader(), without("binding_hash")),
		"no decision":                      mint(t, key, goodHeader(), without("decision_id")),
		"no packet hash":                   mint(t, key, goodHeader(), without("packet_hash")),
		"no login time":                    mint(t, key, goodHeader(), without("auth_time")),
		"a zero login time":                mint(t, key, goodHeader(), with("auth_time", 0)),
		"no factors":                       mint(t, key, goodHeader(), without("amr")),
		"an empty factor list":             mint(t, key, goodHeader(), with("amr", []string{})),
		"an empty factor":                  mint(t, key, goodHeader(), with("amr", []string{"pwd", ""})),
		"a login after the issue":          mint(t, key, goodHeader(), with("auth_time", epoch.Add(time.Hour).Unix())),
		"not a token":                      "abc",
		"four parts":                       mint(t, key, goodHeader(), goodClaims()) + ".x",
		"an empty token":                   "",
	}
	v := verifier(t, key)
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			ap, err := v.Verify(tok)
			if !errors.Is(err, approval.ErrInvalid) || ap.JTI != "" || ap.SubjectID != "" {
				t.Fatalf("accepted or wrong error: %v %+v", err, ap)
			}
		})
	}
}

func TestATamperedOrTruncatedTokenIsRefused(t *testing.T) { // A2138 (4): the high-S spelling of a valid signature is accepted (provider_highs_test.go); a changed claim and a short signature are not
	key := newKey(t)
	v := verifier(t, key)
	tok := mint(t, key, goodHeader(), goodClaims())
	parts := strings.Split(tok, ".")
	cb, _ := b64d(parts[1])
	cb = []byte(strings.Replace(string(cb), "apr_1", "apr_2", 1))
	if _, err := v.Verify(parts[0] + "." + b64(cb) + "." + parts[2]); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("a changed claim verified: %v", err)
	}
	sig, _ := b64d(parts[2])
	// the high-S spelling of the same signature, under a changed claim
	n := elliptic.P256().Params().N
	s := new(big.Int).SetBytes(sig[32:])
	high := make([]byte, 64)
	copy(high[:32], sig[:32])
	new(big.Int).Sub(n, s).FillBytes(high[32:])
	if _, err := v.Verify(parts[0] + "." + b64(cb) + "." + b64(high)); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("a changed claim verified under the high-S spelling: %v", err)
	}
	if _, err := v.Verify(parts[0] + "." + parts[1] + "." + b64(sig[:63])); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("a short signature verified: %v", err)
	}
}

func b64d(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

func TestTheVerifierWillNotStartWithoutItsParts(t *testing.T) { // AGENT-16: no default
	key := newKey(t)
	pub := map[string]*ecdsa.PublicKey{kid: &key.PublicKey}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	bad := map[string]approval.Config{
		"no keys":                       {Issuer: issuer, MaxLifetime: lifetime, Clock: clock.NewManual(epoch)},
		"no issuer":                     {Keys: pub, MaxLifetime: lifetime, Clock: clock.NewManual(epoch)},
		"no lifetime":                   {Keys: pub, Issuer: issuer, Clock: clock.NewManual(epoch)},
		"no clock":                      {Keys: pub, Issuer: issuer, MaxLifetime: lifetime},
		"a negative skew":               {Keys: pub, Issuer: issuer, MaxLifetime: lifetime, Skew: -time.Second, Clock: clock.NewManual(epoch)},
		"a skew not below the lifetime": {Keys: pub, Issuer: issuer, MaxLifetime: lifetime, Skew: lifetime, Clock: clock.NewManual(epoch)},
		"a key that is not P-256":       {Keys: map[string]*ecdsa.PublicKey{kid: &p384.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Clock: clock.NewManual(epoch)},
		"an empty kid":                  {Keys: map[string]*ecdsa.PublicKey{"": &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Clock: clock.NewManual(epoch)},
	}
	for name, c := range bad {
		t.Run(name, func(t *testing.T) {
			if v, err := approval.NewVerifier(c); err == nil || v != nil {
				t.Fatalf("started: %v", err)
			}
		})
	}
}

func TestAnApprovalTokenIsNotAcceptedAfterTheClockMovesPastItsExpiry(t *testing.T) { // INV-21: time only through the clock
	key := newKey(t)
	c := clock.NewManual(epoch)
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Clock: c})
	if err != nil {
		t.Fatal(err)
	}
	tok := mint(t, key, goodHeader(), goodClaims())
	if _, err := v.Verify(tok); err != nil {
		t.Fatal(err)
	}
	c.Advance(lifetime + skew + time.Second)
	if _, err := v.Verify(tok); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("an expired token verified: %v", err)
	}
}

func TestATokenIssuedBeyondTheSkewIntoTheFutureIsRefused(t *testing.T) { // INV-21 (mutant hardening: the issue time is checked on its own, apart from the expiry)
	key := newKey(t)
	c := goodClaims()
	c["iat"] = epoch.Add(skew + time.Second).Unix()
	c["exp"] = epoch.Add(skew + time.Second + time.Minute).Unix()
	if _, err := verifier(t, key).Verify(mint(t, key, goodHeader(), c)); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("%v", err)
	}
}

func TestARespelledSignatureIsRefusedBecauseOneTokenHasOneSpelling(t *testing.T) { // mutant hardening: strict base64
	key := newKey(t)
	v := verifier(t, key)
	tok := mint(t, key, goodHeader(), goodClaims())
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := tok[len(tok)-1]
	i := strings.IndexByte(alphabet, last)
	respelled := tok[:len(tok)-1] + string(alphabet[i^1])
	if _, err := v.Verify(respelled); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("a respelled signature verified: %v", err)
	}
}
