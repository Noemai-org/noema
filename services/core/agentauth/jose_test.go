package agentauth_test

// PGE-02 conformance spike, signature checks (design v3.4 8.3B; Poppy 1.0 sections 4.1, 5.2, 5.3; RFC 7523, RFC 9449, RFC 7638), with the Go standard library only: no new dependency.
// Keys are generated in the test; every token is SYNTHETIC.

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func pad32(b []byte) []byte {
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}

func ecJWK(k *ecdsa.PublicKey) map[string]any {
	return map[string]any{"kty": "EC", "crv": "P-256", "x": b64(pad32(k.X.Bytes())), "y": b64(pad32(k.Y.Bytes()))}
}

func signES256(t *testing.T, k *ecdsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	d := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, k, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + b64(append(pad32(r.Bytes()), pad32(s.Bytes())...))
}

func signPS384(t *testing.T, k *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	d := sha512.Sum384([]byte(in))
	sig, err := rsa.SignPSS(rand.Reader, k, crypto.SHA384, d[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	return in + "." + b64(sig)
}

func newEC(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func jwksOf(kid string, k *ecdsa.PublicKey) []byte {
	j := ecJWK(k)
	j["kid"] = kid
	raw, _ := json.Marshal(map[string]any{"keys": []any{j}})
	return raw
}

const (
	agentID = "https://agent.example/agent.json"
	issuer  = "https://auth.example.test"
)

func TestTheJWKThumbprintFollowsRFC7638(t *testing.T) {
	// RFC 7638 section 3.1 example key and its published thumbprint.
	jwk := []byte(`{"kty":"RSA","n":"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw","e":"AQAB"}`)
	got, err := agentauth.Thumbprint(jwk)
	if err != nil || got != "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestAClientAssertionIsVerifiedAgainstTheAgentsPublishedKeys(t *testing.T) { // E50, Poppy 4.1, RFC 7523
	k := newEC(t)
	set, err := agentauth.ParseJWKS(jwksOf("k1", &k.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	claims := func(mod func(map[string]any)) map[string]any {
		c := map[string]any{"iss": agentID, "sub": agentID, "aud": issuer, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "jti": "j1"}
		if mod != nil {
			mod(c)
		}
		return c
	}
	hdr := map[string]any{"alg": "ES256", "kid": "k1", "typ": "JWT"}
	opts := agentauth.AssertionOptions{ClientID: agentID, Issuer: issuer, MaxLife: 5 * time.Minute, Skew: 30 * time.Second}
	if err := agentauth.VerifyClientAssertion(signES256(t, k, hdr, claims(nil)), set, opts, now); err != nil {
		t.Fatal(err)
	}
	bad := map[string]map[string]any{
		"wrong audience":     claims(func(c map[string]any) { c["aud"] = "https://other.example" }),
		"audience is a list": claims(func(c map[string]any) { c["aud"] = []string{issuer} }),
		"wrong iss":          claims(func(c map[string]any) { c["iss"] = "https://evil.example/agent.json" }),
		"sub differs":        claims(func(c map[string]any) { c["sub"] = "https://evil.example/agent.json" }),
		"expired":            claims(func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() }),
		"too long lived":     claims(func(c map[string]any) { c["exp"] = now.Add(10 * time.Minute).Unix() }),
		"no jti":             claims(func(c map[string]any) { delete(c, "jti") }),
		"no exp":             claims(func(c map[string]any) { delete(c, "exp") }),
	}
	for name, c := range bad {
		if err := agentauth.VerifyClientAssertion(signES256(t, k, hdr, c), set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	other := newEC(t)
	if err := agentauth.VerifyClientAssertion(signES256(t, other, hdr, claims(nil)), set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a token signed by an unpublished key: %v", err)
	}
	if err := agentauth.VerifyClientAssertion(signES256(t, k, map[string]any{"alg": "ES256", "kid": "nope"}, claims(nil)), set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("an unknown key id: %v", err)
	}
	for _, alg := range []string{"none", "HS256", "ES384", "RS256"} {
		if err := agentauth.VerifyClientAssertion(signES256(t, k, map[string]any{"alg": alg, "kid": "k1"}, claims(nil)), set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("alg %s: %v", alg, err)
		}
	}
	if err := agentauth.VerifyClientAssertion("a.b", set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatal("a token with two parts passed")
	}
	tok := signES256(t, k, hdr, claims(nil))
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + b64([]byte(`{"iss":"`+agentID+`","sub":"`+agentID+`","aud":"`+issuer+`","iat":1,"exp":`+"9999999999"+`,"jti":"j1"}`)) + "." + parts[2]
	if err := agentauth.VerifyClientAssertion(tampered, set, opts, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatal("a tampered payload passed")
	}
	if err := agentauth.VerifyClientAssertion(tok, set, agentauth.AssertionOptions{ClientID: agentID, Issuer: issuer, Skew: time.Second}, now); !errors.Is(err, agentauth.ErrNotConfigured) {
		t.Fatalf("an unset lifetime was accepted: %v", err)
	}
}

func TestPS384AssertionsAreAccepted(t *testing.T) { // Poppy 4.1: ES256 and PS384 both
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwk := map[string]any{"kty": "RSA", "kid": "r1", "n": b64(k.N.Bytes()), "e": b64(big.NewInt(int64(k.E)).Bytes())}
	raw, _ := json.Marshal(map[string]any{"keys": []any{jwk}})
	set, err := agentauth.ParseJWKS(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	c := map[string]any{"iss": agentID, "sub": agentID, "aud": issuer, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "jti": "j2"}
	opts := agentauth.AssertionOptions{ClientID: agentID, Issuer: issuer, MaxLife: 5 * time.Minute, Skew: 30 * time.Second}
	if err := agentauth.VerifyClientAssertion(signPS384(t, k, map[string]any{"alg": "PS384", "kid": "r1"}, c), set, opts, now); err != nil {
		t.Fatal(err)
	}
}

func TestAJWKSWithAPrivateMemberOrAnUnsupportedKeyIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"private d": `{"keys":[{"kty":"EC","crv":"P-256","kid":"a","x":"AA","y":"AA","d":"AA"}]}`,
		"curve":     `{"keys":[{"kty":"EC","crv":"P-384","kid":"a","x":"AA","y":"AA"}]}`,
		"off curve": `{"keys":[{"kty":"EC","crv":"P-256","kid":"a","x":"AQ","y":"AQ"}]}`,
		"no kid":    `{"keys":[{"kty":"EC","crv":"P-256","x":"AA","y":"AA"}]}`,
		"oct":       `{"keys":[{"kty":"oct","kid":"a","k":"AA"}]}`,
		"small rsa": `{"keys":[{"kty":"RSA","kid":"a","n":"AQAB","e":"AQAB"}]}`,
		"not json":  `[`,
		"empty":     `{"keys":[]}`,
	} {
		if _, err := agentauth.ParseJWKS([]byte(doc)); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func delegation(t *testing.T, root *ecdsa.PrivateKey, del *ecdsa.PublicKey, mod func(map[string]any), hmod func(map[string]any)) string {
	t.Helper()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	c := map[string]any{"iss": agentID, "cnf": map[string]any{"jwk": ecJWK(del)}, "iat": now.Add(-time.Hour).Unix(), "exp": now.Add(time.Hour).Unix(), "jti": "d1"}
	if mod != nil {
		mod(c)
	}
	h := map[string]any{"alg": "ES256", "typ": "poppy-delegation+jwt", "kid": "root"}
	if hmod != nil {
		hmod(h)
	}
	return signES256(t, root, h, c)
}

func sessionJWT(t *testing.T, del *ecdsa.PrivateKey, dlg string, mod func(map[string]any), hmod func(map[string]any)) string {
	t.Helper()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	th, _ := agentauth.Thumbprint(mustJSON(ecJWK(&del.PublicKey)))
	c := map[string]any{"iss": agentID, "aud": issuer, "sid": "sid-1", "sub": "usr_1", "htm": "POST", "htu": "https://api.example.test/orders/1/exchanges", "iat": now.Unix(), "jti": "s1"}
	if mod != nil {
		mod(c)
	}
	h := map[string]any{"typ": "poppy-session+jwt", "alg": "ES256", "kid": th, "poppy_dlg": dlg}
	if hmod != nil {
		hmod(h)
	}
	return signES256(t, del, h, c)
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestASessionHeaderNeedsAValidDelegationFromAPublishedKey(t *testing.T) { // E50, Poppy 5.2 and 5.3
	root, del := newEC(t), newEC(t)
	set, _ := agentauth.ParseJWKS(func() []byte {
		j := ecJWK(&root.PublicKey)
		j["kid"] = "root"
		return mustJSON(map[string]any{"keys": []any{j}})
	}())
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	req := agentauth.SessionRequest{ClientID: agentID, Company: issuer, Method: "POST", URL: "https://api.example.test/orders/1/exchanges", Window: time.Minute}
	dlg := delegation(t, root, &del.PublicKey, nil, nil)
	got, err := agentauth.VerifySession(sessionJWT(t, del, dlg, nil, nil), set, req, now)
	if err != nil || got.UserID != "usr_1" || got.SessionID != "sid-1" || got.Agent != agentID || got.DelegatedKey == "" {
		t.Fatalf("%v %+v", err, got)
	}
	wrongKeyDel := newEC(t)
	cases := map[string]string{
		"no delegation":             sessionJWT(t, del, "", nil, func(h map[string]any) { delete(h, "poppy_dlg") }),
		"signed by the root key":    sessionJWT(t, root, dlg, nil, nil),
		"signed by another key":     sessionJWT(t, wrongKeyDel, dlg, nil, nil),
		"delegation by unknown key": sessionJWT(t, del, delegation(t, newEC(t), &del.PublicKey, nil, nil), nil, nil),
		"delegation wrong type":     sessionJWT(t, del, delegation(t, root, &del.PublicKey, nil, func(h map[string]any) { h["typ"] = "JWT" }), nil, nil),
		"delegation other issuer":   sessionJWT(t, del, delegation(t, root, &del.PublicKey, func(c map[string]any) { c["iss"] = "https://evil.example/agent.json" }, nil), nil, nil),
		"delegation expired":        sessionJWT(t, del, delegation(t, root, &del.PublicKey, func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() }, nil), nil, nil),
		"delegation over 24 hours": sessionJWT(t, del, delegation(t, root, &del.PublicKey, func(c map[string]any) {
			c["iat"] = now.Add(-30 * time.Hour).Unix()
			c["exp"] = now.Add(time.Hour).Unix()
		}, nil), nil, nil),
		"wrong audience":            sessionJWT(t, del, dlg, func(c map[string]any) { c["aud"] = "https://other.example" }, nil),
		"wrong method":              sessionJWT(t, del, dlg, func(c map[string]any) { c["htm"] = "GET" }, nil),
		"wrong url":                 sessionJWT(t, del, dlg, func(c map[string]any) { c["htu"] = "https://api.example.test/other" }, nil),
		"stale":                     sessionJWT(t, del, dlg, func(c map[string]any) { c["iat"] = now.Add(-10 * time.Minute).Unix() }, nil),
		"from the future":           sessionJWT(t, del, dlg, func(c map[string]any) { c["iat"] = now.Add(10 * time.Minute).Unix() }, nil),
		"wrong issuer":              sessionJWT(t, del, dlg, func(c map[string]any) { c["iss"] = "https://evil.example/agent.json" }, nil),
		"wrong type":                sessionJWT(t, del, dlg, nil, func(h map[string]any) { h["typ"] = "JWT" }),
		"kid is not the thumbprint": sessionJWT(t, del, dlg, nil, func(h map[string]any) { h["kid"] = "other" }),
		"no user":                   sessionJWT(t, del, dlg, func(c map[string]any) { delete(c, "sub") }, nil),
		"no session id":             sessionJWT(t, del, dlg, func(c map[string]any) { delete(c, "sid") }, nil),
	}
	for name, tok := range cases {
		if _, err := agentauth.VerifySession(tok, set, req, now); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestTheSessionJWTBindsTheAccessTokenWhenOneIsSent(t *testing.T) { // Poppy 5.3 step 3
	root, del := newEC(t), newEC(t)
	set, _ := agentauth.ParseJWKS(func() []byte {
		j := ecJWK(&root.PublicKey)
		j["kid"] = "root"
		return mustJSON(map[string]any{"keys": []any{j}})
	}())
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	dlg := delegation(t, root, &del.PublicKey, nil, nil)
	ath := func(tok string) string { h := sha256.Sum256([]byte(tok)); return b64(h[:]) }
	req := agentauth.SessionRequest{ClientID: agentID, Company: issuer, Method: "POST", URL: "https://api.example.test/orders/1/exchanges", Window: time.Minute, AccessToken: "token-one"}
	if _, err := agentauth.VerifySession(sessionJWT(t, del, dlg, func(c map[string]any) { c["ath"] = ath("token-one") }, nil), set, req, now); err != nil {
		t.Fatal(err)
	}
	if _, err := agentauth.VerifySession(sessionJWT(t, del, dlg, func(c map[string]any) { c["ath"] = ath("token-two") }, nil), set, req, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("another token's hash passed: %v", err)
	}
	if _, err := agentauth.VerifySession(sessionJWT(t, del, dlg, nil, nil), set, req, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a missing ath passed with a token: %v", err)
	}
	noTok := agentauth.SessionRequest{ClientID: agentID, Company: issuer, Method: "POST", URL: "https://api.example.test/orders/1/exchanges", Window: time.Minute}
	if _, err := agentauth.VerifySession(sessionJWT(t, del, dlg, func(c map[string]any) { c["ath"] = ath("x") }, nil), set, noTok, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("ath without a token passed: %v", err)
	}
}

func TestADPoPProofGivesTheKeyThumbprintTheTokenIsBoundTo(t *testing.T) { // OD-P-412, RFC 9449
	k := newEC(t)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	mk := func(cmod func(map[string]any), hmod func(map[string]any)) string {
		c := map[string]any{"jti": "p1", "htm": "POST", "htu": issuer + "/token", "iat": now.Unix()}
		if cmod != nil {
			cmod(c)
		}
		h := map[string]any{"typ": "dpop+jwt", "alg": "ES256", "jwk": ecJWK(&k.PublicKey)}
		if hmod != nil {
			hmod(h)
		}
		return signES256(t, k, h, c)
	}
	req := agentauth.DPoPRequest{Method: "POST", URL: issuer + "/token", Window: time.Minute}
	jkt, err := agentauth.VerifyDPoP(mk(nil, nil), req, now)
	want, _ := agentauth.Thumbprint(mustJSON(ecJWK(&k.PublicKey)))
	if err != nil || jkt != want {
		t.Fatalf("%q %v", jkt, err)
	}
	for name, tok := range map[string]string{
		"wrong type":            mk(nil, func(h map[string]any) { h["typ"] = "JWT" }),
		"wrong method":          mk(func(c map[string]any) { c["htm"] = "GET" }, nil),
		"wrong url":             mk(func(c map[string]any) { c["htu"] = issuer + "/other" }, nil),
		"stale":                 mk(func(c map[string]any) { c["iat"] = now.Add(-time.Hour).Unix() }, nil),
		"no jti":                mk(func(c map[string]any) { delete(c, "jti") }, nil),
		"no jwk":                mk(nil, func(h map[string]any) { delete(h, "jwk") }),
		"private key":           mk(nil, func(h map[string]any) { j := ecJWK(&k.PublicKey); j["d"] = "AA"; h["jwk"] = j }),
		"jwk is not the signer": mk(nil, func(h map[string]any) { h["jwk"] = ecJWK(&newEC(t).PublicKey) }),
	} {
		if _, err := agentauth.VerifyDPoP(tok, req, now); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := agentauth.VerifyDPoP(mk(nil, nil), agentauth.DPoPRequest{Method: "POST", URL: issuer + "/token"}, now); !errors.Is(err, agentauth.ErrNotConfigured) {
		t.Fatalf("an unset window was accepted: %v", err)
	}
}

func TestASeenJTIIsRefused(t *testing.T) { // RFC 9449 section 11.1
	seen := agentauth.NewReplayCache(1000)
	exp := time.Date(2027, 1, 1, 12, 5, 0, 0, time.UTC)
	now := exp.Add(-time.Minute)
	if !seen.First("agent|j1", exp, now) || seen.First("agent|j1", exp, now) {
		t.Fatal("a jti was accepted twice, or the first was refused")
	}
	if !seen.First("agent|j1", exp.Add(time.Hour), exp.Add(time.Minute)) {
		t.Fatal("an expired entry still blocks")
	}
}
