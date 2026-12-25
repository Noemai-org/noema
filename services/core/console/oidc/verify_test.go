package oidc_test

// UI-08 slice 1 (REQ-SEC-001, INV-12, INV-16; A2022): the ID token of the enterprise's identity provider is checked with ONE fixed algorithm per provider (ES256 or RS256), the keys
// the deployment mounted, and the claims below; anything else is one refusal that names no cause. All keys, tokens and people here are SYNTHETIC.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var t0 = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

// testClock is a clock a test can move forward and back (clock jumps).
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func newTestClock() *testClock { return &testClock{t: t0} }
func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *testClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.Now().Add(d)
	return ch
}
func (c *testClock) Set(t time.Time)     { c.mu.Lock(); c.t = t; c.mu.Unlock() }
func (c *testClock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var _ clock.Clock = (*testClock)(nil)

const tenant = "ten_bench1"

type rig struct {
	p       *idptest.Provider
	clk     *testClock
	cl      *oidc.Client
	browser *http.Client // one person's browser: it keeps the provider's own session cookie, and follows no redirect
}

func newRig(t *testing.T, alg string, mod func(*oidc.Config)) *rig {
	t.Helper()
	clk := newTestClock()
	p := idptest.New(idptest.Options{Alg: alg, Tenant: tenant, Now: clk.Now})
	t.Cleanup(p.Close)
	cfg := oidc.Config{
		Issuer: p.Issuer(), ClientID: p.ClientID, ClientSecret: p.ClientSecret, RedirectURI: "https://console.example.invalid/console/v1/login/callback", ActionRedirectURI: "https://console.example.invalid/console/v1/actions/callback",
		AuthorizeURL: p.AuthorizeURL(), TokenURL: p.TokenURL(), Alg: alg, GroupsClaim: "groups", TenantID: tenant, Keys: p.KeysJSON(),
		MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, PendingTTL: 2 * time.Minute, MaxPending: 8, Timeout: 5 * time.Second, HTTP: p.HTTPClient(), Clock: clk,
	}
	if mod != nil {
		mod(&cfg)
	}
	cl, err := oidc.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	jar, _ := cookiejar.New(nil)
	b := *p.HTTPClient()
	b.Jar = jar
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &rig{p: p, clk: clk, cl: cl, browser: &b}
}

var alice = idptest.Person{Subject: "usr_alice1", Groups: []string{"noema-ops"}, Tenant: tenant, AuthAgo: 20 * time.Second}

func (r *rig) valid() map[string]any { return r.p.Claims(alice, "n-1") }

func mustRefuse(t *testing.T, what string, id oidc.Identity, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: accepted (%+v)", what, id)
		return
	}
	if !errors.Is(err, oidc.ErrRefused) {
		t.Errorf("%s: the error is not ErrRefused: %v", what, err)
	}
}

func TestAValidTokenIsAcceptedUnderEachAlgorithm(t *testing.T) {
	for _, alg := range []string{"ES256", "RS256"} {
		r := newRig(t, alg, nil)
		id, err := r.cl.VerifyIDToken(r.p.Sign(r.valid()), "n-1")
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if id.Subject != "usr_alice1" || len(id.Groups) != 1 || id.Groups[0] != "noema-ops" {
			t.Errorf("%s: identity %+v", alg, id)
		}
		if !id.AuthTime.Equal(t0.Add(-20 * time.Second)) {
			t.Errorf("%s: the fresh-login time is not the signed auth_time: %v", alg, id.AuthTime)
		}
	}
}

// A2022: a provider has one fixed algorithm. A token under the other algorithm, under none, or under a MAC keyed with the public key (key confusion) is refused.
func TestOnlyTheConfiguredAlgorithmIsAccepted(t *testing.T) {
	for _, alg := range []string{"ES256", "RS256"} {
		r := newRig(t, alg, nil)
		other := map[string]string{"ES256": "RS256", "RS256": "ES256"}[alg]
		hdr := func(a string) map[string]any { return map[string]any{"alg": a, "kid": r.p.Kid, "typ": "JWT"} }
		for _, a := range []string{"none", "None", "NONE", "HS256", "HS384", "HS512", "ES384", "RS384", "PS256", "EdDSA", other, strings.ToLower(alg), alg + " ", ""} {
			id, err := r.cl.VerifyIDToken(r.p.SignRaw(hdr(a), r.valid()), "n-1")
			mustRefuse(t, alg+" configured, header alg "+a, id, err)
		}
		// alg none with an empty signature, written by hand
		none := b64(map[string]any{"alg": "none", "kid": r.p.Kid}) + "." + b64(r.valid()) + "."
		id, err := r.cl.VerifyIDToken(none, "n-1")
		mustRefuse(t, alg+": alg=none, empty signature", id, err)
		// key confusion: an HS256 token whose MAC key is the provider's public key document
		hs := b64(map[string]any{"alg": "HS256", "kid": r.p.Kid}) + "." + b64(r.valid())
		mac := hmac.New(sha256.New, r.p.KeysJSON())
		mac.Write([]byte(hs))
		id, err = r.cl.VerifyIDToken(hs+"."+rawb64(mac.Sum(nil)), "n-1")
		mustRefuse(t, alg+": HS256 keyed with the public key", id, err)
	}
}

func TestAHeaderThatCouldNameOrChangeTheKeyIsRefused(t *testing.T) {
	r := newRig(t, "ES256", nil)
	for _, member := range []string{"jwk", "jku", "x5u", "x5c", "crit", "zip"} {
		h := map[string]any{"alg": "ES256", "kid": r.p.Kid, "typ": "JWT", member: "x"}
		id, err := r.cl.VerifyIDToken(r.p.SignRaw(h, r.valid()), "n-1")
		mustRefuse(t, "header member "+member, id, err)
	}
	for _, kid := range []any{nil, "", "unknown-key", 7} {
		h := map[string]any{"alg": "ES256", "typ": "JWT"}
		if kid != nil {
			h["kid"] = kid
		}
		id, err := r.cl.VerifyIDToken(r.p.SignRaw(h, r.valid()), "n-1")
		mustRefuse(t, "kid", id, err)
	}
}

func TestATokenSignedByAnotherProviderOrTamperedIsRefused(t *testing.T) {
	for _, alg := range []string{"ES256", "RS256"} {
		r := newRig(t, alg, nil)
		other := idptest.New(idptest.Options{Alg: alg, Tenant: tenant, Now: r.clk.Now})
		defer other.Close()
		id, err := r.cl.VerifyIDToken(other.Sign(other.Claims(alice, "n-1")), "n-1") // same kid, other key
		mustRefuse(t, alg+": another provider's key", id, err)
		good := r.p.Sign(r.valid())
		parts := strings.Split(good, ".")
		forged := r.valid()
		forged["sub"] = "usr_mallory"
		id, err = r.cl.VerifyIDToken(parts[0]+"."+b64(forged)+"."+parts[2], "n-1")
		mustRefuse(t, alg+": claims replaced, signature kept", id, err)
		id, err = r.cl.VerifyIDToken(good[:len(good)-2]+"AA", "n-1")
		mustRefuse(t, alg+": signature changed", id, err)
		id, err = r.cl.VerifyIDToken(parts[0]+"."+parts[1], "n-1")
		mustRefuse(t, alg+": two parts", id, err)
		id, err = r.cl.VerifyIDToken(good+".x", "n-1")
		mustRefuse(t, alg+": four parts", id, err)
		id, err = r.cl.VerifyIDToken(strings.Repeat("A", 20000), "n-1")
		mustRefuse(t, alg+": a huge token", id, err)
		id, err = r.cl.VerifyIDToken("", "n-1")
		mustRefuse(t, alg+": empty", id, err)
	}
}

func TestTheClaimsAreChecked(t *testing.T) {
	r := newRig(t, "ES256", nil)
	set := func(k string, v any) func(map[string]any) { return func(c map[string]any) { c[k] = v } }
	del := func(k string) func(map[string]any) { return func(c map[string]any) { delete(c, k) } }
	now := t0.Unix()
	cases := map[string]func(map[string]any){
		"issuer is another":               set("iss", "https://other.example.invalid"),
		"issuer has a trailing slash":     set("iss", r.p.Issuer()+"/"),
		"issuer missing":                  del("iss"),
		"audience is another client":      set("aud", "someone-else"),
		"audience is a list with another": set("aud", []string{"someone-else", r.p.ClientID}),
		"audience missing":                del("aud"),
		"audience is a number":            set("aud", 7),
		"expired beyond the skew":         set("exp", now-31),
		"exp missing":                     del("exp"),
		"exp is a string":                 set("exp", "1798102800"),
		"exp is a float":                  set("exp", 1798102800.5),
		"issued in the future":            func(c map[string]any) { c["iat"] = now + 31; c["exp"] = now + 400 },
		"iat missing":                     del("iat"),
		"lifetime above the ceiling":      set("exp", now+16*60),
		"exp before iat":                  func(c map[string]any) { c["exp"] = now - 100; c["iat"] = now - 10 },
		"nonce is another":                set("nonce", "n-2"),
		"nonce missing":                   del("nonce"),
		"nonce empty":                     set("nonce", ""),
		"subject missing":                 del("sub"),
		"subject empty":                   set("sub", ""),
		"subject too long":                set("sub", strings.Repeat("u", 129)),
		"subject is a number":             set("sub", 12),
		"tenant claim missing":            del("tenant_id"),
		"tenant claim is another tenant":  set("tenant_id", "ten_other1"),
		"auth_time missing":               del("auth_time"),
		"auth_time in the future":         set("auth_time", now+31),
		"auth_time after iat":             func(c map[string]any) { c["iat"] = now - 100; c["exp"] = now + 400; c["auth_time"] = now - 50 },
		"groups is a string":              set("groups", "noema-ops"),
		"groups holds a number":           set("groups", []any{"noema-ops", 3}),
		"groups is an object":             set("groups", map[string]any{"a": "b"}),
		"groups too many":                 set("groups", manyGroups(1001)),
		"a group name is far too long":    set("groups", []string{strings.Repeat("g", 1025)}),
		"authorized party is another":     func(c map[string]any) { c["aud"] = []string{r.p.ClientID, "x"}; c["azp"] = "x" },
		"multiple audiences, no azp":      set("aud", []string{r.p.ClientID, "x"}),
	}
	for name, mod := range cases {
		c := r.valid()
		mod(c)
		id, err := r.cl.VerifyIDToken(r.p.Sign(c), "n-1")
		mustRefuse(t, name, id, err)
	}
	// What is allowed: inside the skew, a list audience with the matching azp, no groups at all.
	ok := map[string]func(map[string]any){
		"expired inside the skew": set("exp", now-29),
		"audience list with azp":  func(c map[string]any) { c["aud"] = []string{r.p.ClientID, "x"}; c["azp"] = r.p.ClientID },
		"no groups claim":         del("groups"),
		"empty groups":            set("groups", []string{}),
	}
	for name, mod := range ok {
		c := r.valid()
		mod(c)
		if name == "expired inside the skew" {
			c["iat"] = now - 600
			c["auth_time"] = now - 700
		}
		if _, err := r.cl.VerifyIDToken(r.p.Sign(c), "n-1"); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
}

func manyGroups(n int) []string {
	g := make([]string, n)
	for i := range g {
		g[i] = "g"
	}
	return g
}

// Clock jumps: the token is judged by the clock it is checked with. A clock moved back past the issue time refuses; moved forward past the expiry refuses.
func TestClockJumpsRefuse(t *testing.T) {
	r := newRig(t, "ES256", nil)
	tok := r.p.Sign(r.valid())
	r.clk.Add(-5 * time.Minute)
	id, err := r.cl.VerifyIDToken(tok, "n-1")
	mustRefuse(t, "clock moved back five minutes: the token is from the future", id, err)
	r.clk.Set(t0.Add(11 * time.Minute))
	id, err = r.cl.VerifyIDToken(tok, "n-1")
	mustRefuse(t, "clock moved forward past exp", id, err)
	r.clk.Set(t0)
	if _, err := r.cl.VerifyIDToken(tok, "n-1"); err != nil {
		t.Fatalf("the same token at the right time: %v", err)
	}
}

// One refusal for every cause: the error text names none (INV-16), and a closed Reason exists for the operator's log.
func TestEveryRefusalReadsTheSame(t *testing.T) {
	r := newRig(t, "ES256", nil)
	seen := map[string]bool{}
	reasons := map[string]bool{}
	for _, tok := range []string{"", "a.b.c", r.p.Sign(map[string]any{"iss": "x"}), r.p.SignRaw(map[string]any{"alg": "none"}, r.valid())} {
		_, err := r.cl.VerifyIDToken(tok, "n-1")
		if err == nil {
			t.Fatal("accepted")
		}
		seen[err.Error()] = true
		reasons[oidc.Reason(err)] = true
	}
	if len(seen) != 1 {
		t.Errorf("the refusal text differs by cause: %v", seen)
	}
	if len(reasons) < 3 {
		t.Errorf("the operator's reasons do not distinguish causes: %v", reasons)
	}
	for k := range reasons {
		if k == "" || strings.ContainsAny(k, " :") {
			t.Errorf("a reason is not a closed word: %q", k)
		}
	}
}

func TestKeyFilesAreCheckedAtLoad(t *testing.T) {
	es := idptest.New(idptest.Options{Alg: "ES256"})
	defer es.Close()
	rs := idptest.New(idptest.Options{Alg: "RS256"})
	defer rs.Close()
	if _, err := oidc.ParseKeys(es.KeysJSON(), "ES256"); err != nil {
		t.Fatalf("ES256 file as ES256: %v", err)
	}
	if _, err := oidc.ParseKeys(rs.KeysJSON(), "RS256"); err != nil {
		t.Fatalf("RS256 file as RS256: %v", err)
	}
	// key confusion at load: the algorithm configured is one, the key in the file is of the other kind
	if _, err := oidc.ParseKeys(rs.KeysJSON(), "ES256"); err == nil {
		t.Error("an RSA key accepted for ES256")
	}
	if _, err := oidc.ParseKeys(es.KeysJSON(), "RS256"); err == nil {
		t.Error("an EC key accepted for RS256")
	}
	bad := map[string]string{
		"empty":                `{"keys":[]}`,
		"not json":             `nope`,
		"no kid":               `{"keys":[{"kty":"EC","crv":"P-256","x":"AA","y":"AA"}]}`,
		"other curve":          `{"keys":[{"kty":"EC","crv":"P-384","kid":"a","x":"AA","y":"AA"}]}`,
		"point not on curve":   `{"keys":[{"kty":"EC","crv":"P-256","kid":"a","x":"AQ","y":"AQ"}]}`,
		"symmetric key":        `{"keys":[{"kty":"oct","kid":"a","k":"AAAA"}]}`,
		"unknown member":       `{"keys":[],"extra":1}`,
		"for encryption":       `{"keys":[{"kty":"EC","crv":"P-256","kid":"a","use":"enc","x":"AA","y":"AA"}]}`,
		"declares another alg": strings.Replace(string(es.KeysJSON()), `"alg":"ES256"`, `"alg":"ES384"`, 1),
		"private member":       strings.Replace(string(es.KeysJSON()), `"kty":"EC"`, `"kty":"EC","d":"AAAA"`, 1),
		"duplicate kid":        dupKid(es.KeysJSON()),
	}
	for name, doc := range bad {
		if _, err := oidc.ParseKeys([]byte(doc), "ES256"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := oidc.ParseKeys(rs.KeysJSON(), "RS256"); err != nil {
		t.Fatal(err)
	}
	small := `{"keys":[{"kty":"RSA","kid":"a","n":"` + b64raw(make([]byte, 128)) + `","e":"AQAB"}]}`
	if _, err := oidc.ParseKeys([]byte(small), "RS256"); err == nil {
		t.Error("a 1024-bit RSA key accepted")
	}
	if _, err := oidc.ParseKeys([]byte(`{"keys":[{"kty":"RSA","kid":"a","n":"`+b64raw(append([]byte{0xff}, make([]byte, 255)...))+`","e":"AQ"}]}`), "RS256"); err == nil {
		t.Error("an RSA key with exponent 1 accepted")
	}
}

func dupKid(doc []byte) string {
	var d struct {
		Keys []json.RawMessage `json:"keys"`
	}
	_ = json.Unmarshal(doc, &d)
	d.Keys = append(d.Keys, d.Keys[0])
	out, _ := json.Marshal(d)
	return string(out)
}

// The kind of key is checked against the configured algorithm even when the file does not declare an algorithm (key confusion at load).
func TestAKeyWithNoDeclaredAlgorithmIsStillOfTheRightKind(t *testing.T) {
	es := idptest.New(idptest.Options{Alg: "ES256"})
	defer es.Close()
	rs := idptest.New(idptest.Options{Alg: "RS256"})
	defer rs.Close()
	strip := func(doc []byte) []byte {
		var d map[string][]map[string]any
		_ = json.Unmarshal(doc, &d)
		for _, k := range d["keys"] {
			delete(k, "alg")
			delete(k, "use")
		}
		out, _ := json.Marshal(d)
		return out
	}
	if _, err := oidc.ParseKeys(strip(es.KeysJSON()), "ES256"); err != nil {
		t.Fatal(err)
	}
	if _, err := oidc.ParseKeys(strip(es.KeysJSON()), "RS256"); err == nil {
		t.Error("an EC key with no declared algorithm accepted for RS256")
	}
	if _, err := oidc.ParseKeys(strip(rs.KeysJSON()), "ES256"); err == nil {
		t.Error("an RSA key with no declared algorithm accepted for ES256")
	}
}
