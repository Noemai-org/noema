package main

// A2222 (REQ-SEC-001, REQ-API-004, REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17; A2029, A2022): the login service against the core's own adapter, over real HTTP. What the core reads
// (the key set, the bearer token, the directory answer) is what the service serves, and every way the adapter must refuse is tried.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

func TestTheCoreAcceptsATokenOfTheServiceAndTakesItsTenantAndRole(t *testing.T) { // REQ-SEC-001, INV-12
	r := newRig(t, rigOptions{})
	for role, want := range roleOf {
		tok, err := r.issue("-role", role)
		if err != nil {
			t.Fatal(err)
		}
		p, err := r.core.Authenticate(context.Background(), tok)
		if err != nil {
			t.Fatalf("role %s: %v", role, err)
		}
		if p.ID != "usr_ops1" || p.Tenant != tenantA || p.Role != want || p.AssertedBy != issuerURL {
			t.Fatalf("role %s: %+v", role, p)
		}
	}
}

func TestTheKeySetIsPublicKeysOnlyAndTheCoreLoadsIt(t *testing.T) { // REQ-SEC-001: no private member, one key, one algorithm
	r := newRig(t, rigOptions{})
	doc := r.svc.KeysDocument()
	if len(doc) == 0 {
		t.Fatal("no key set")
	}
	var set struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(doc, &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("%v %s", err, doc)
	}
	k := set.Keys[0]
	if k["kty"] != "EC" || k["crv"] != "P-256" || k["alg"] != "ES256" || k["use"] != "sig" || k["kid"] != kid {
		t.Fatalf("%v", k)
	}
	for _, private := range []string{"d", "p", "q", "k"} {
		if _, ok := k[private]; ok {
			t.Fatalf("the key set holds the private member %q", private)
		}
	}
	for _, base := range []string{r.directory.URL, r.console.URL} { // both listeners serve the same set
		res, err := http.Get(base + "/jwks.json")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") || string(body) != string(doc) {
			t.Fatalf("%s: %d %q", base, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
}

func TestTheCoreRefusesWhatTheServiceMustNotBeTrustedFor(t *testing.T) { // INV-12, INV-16, A2022
	r := newRig(t, rigOptions{})
	signed := func(claims map[string]any) string { return signWith(t, r.key, kid, "ES256", claims) }
	good := func() map[string]any {
		return map[string]any{"iss": issuerURL, "aud": coreAudience, "sub": "usr_ops1", "tenant_id": tenantA, groupsClaim: []string{"ops"}, "iat": rigEpoch.Unix(), "exp": rigEpoch.Add(idTokenTTL).Unix()}
	}
	with := func(k string, v any) map[string]any { c := good(); c[k] = v; return c }
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cases := map[string]func() (string, error){
		"the audience of another service":  func() (string, error) { return r.issue("-aud", "someone-else") },
		"another issuer":                   func() (string, error) { return r.issue("-iss", "https://elsewhere.invalid") },
		"a tenant the core does not serve": func() (string, error) { return r.issue("-tenant", "ten_unknown") },
		"expired": func() (string, error) {
			tok, err := r.issue("-ttl", "1m")
			r.clk.Advance(2 * time.Minute)
			return tok, err
		},
		"a group that maps to no role":         func() (string, error) { return signed(with(groupsClaim, []string{"staff"})), nil },
		"two roles":                            func() (string, error) { return signed(with(groupsClaim, []string{"ops", "approver"})), nil },
		"a lifetime over the ceiling":          func() (string, error) { return signed(with("exp", rigEpoch.Add(16*time.Minute).Unix())), nil },
		"a subject the Record cannot carry":    func() (string, error) { return signed(with("sub", "usr:colon")), nil },
		"the algorithm RS256 in the header":    func() (string, error) { return signWith(t, r.key, kid, "RS256", good()), nil },
		"the algorithm none":                   func() (string, error) { return signWith(t, r.key, kid, "none", good()), nil },
		"a key the service never published":    func() (string, error) { return signWith(t, other, kid, "ES256", good()), nil },
		"a key id the service never published": func() (string, error) { return signWith(t, r.key, "bench-k2", "ES256", good()), nil },
	}
	for name, mk := range cases {
		tok, err := mk()
		if err != nil {
			continue // the issuer itself refused to sign it: also a refusal
		}
		if _, err := r.core.Authenticate(context.Background(), tok); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: the core did not refuse it (%v)", name, err)
		}
	}
}

func TestTheIssuerCanNameItsIssuerAndKeepsTheOldOneWhenNoneIsNamed(t *testing.T) { // REQ-SEC-001: additive flag
	r := newRig(t, rigOptions{})
	tok, err := r.issue("-iss", "https://named.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if got := claimsOf(t, tok)["iss"]; got != "https://named.invalid" {
		t.Fatalf("iss %v", got)
	}
	args := []string{"issue", "-key", r.dir + "/private.pem", "-kid", kid, "-aud", coreAudience, "-tenant", tenantA, "-principal", "usr_ops1", "-role", "ops", "-ttl", "5m"}
	var out strings.Builder
	if err := run(args, &out, r.clk); err != nil {
		t.Fatal(err)
	}
	if got := claimsOf(t, strings.TrimSpace(out.String()))["iss"]; got != session.Issuer {
		t.Fatalf("the default issuer changed: %v", got)
	}
	for _, bad := range []string{"", " ", "has space", strings.Repeat("a", 257), "x\ny"} {
		if _, err := r.issue("-iss", bad); err == nil {
			t.Fatalf("issuer %q accepted", bad)
		}
	}
}

func TestTheDirectoryAnswersForTheCoreAndFailsClosed(t *testing.T) { // REQ-TRU-017 (b), INV-16, INV-17
	r := newRig(t, rigOptions{})
	ask := func(tenant, sub string) (bool, error) { return r.core.InForce(context.Background(), tenant, sub) }
	for _, c := range []struct {
		tenant, sub string
		want        bool
	}{
		{tenantA, "usr_ops1", true}, {tenantA, "usr_appr1", true}, {tenantB, "usr_opsb1", true},
		{tenantA, "usr_gone1", false},   // listed and not active
		{tenantA, "usr_nobody1", false}, // not listed
		{tenantA, "usr_opsb1", false},   // listed in the other tenant only
		{tenantB, "usr_ops1", false},
	} {
		got, err := ask(c.tenant, c.sub)
		if err != nil || got != c.want {
			t.Errorf("%s/%s: %v %v, want %v", c.tenant, c.sub, got, err, c.want)
		}
	}
}

func TestTheDirectoryAnswerIsExactlyTheThreeMembersTheAdapterReads(t *testing.T) { // REQ-TRU-017 (b)
	r := newRig(t, rigOptions{})
	res := r.directoryGet("usr_ops1", tenantA, "Bearer "+credential)
	if res.status != 200 || !strings.HasPrefix(res.ctype, "application/json") {
		t.Fatalf("%d %q", res.status, res.ctype)
	}
	dec := json.NewDecoder(strings.NewReader(res.body))
	dec.DisallowUnknownFields()
	var a struct {
		Sub    string `json:"sub"`
		Tenant string `json:"tenant_id"`
		Active *bool  `json:"active"`
	}
	if err := dec.Decode(&a); err != nil || a.Sub != "usr_ops1" || a.Tenant != tenantA || a.Active == nil || !*a.Active {
		t.Fatalf("%v %+v %s", err, a, res.body)
	}
	if res.cache != "no-store" {
		t.Fatalf("an answer about standing must not be cached: %q", res.cache)
	}
}

func TestTheDirectoryRefusesWhoDoesNotHoldTheCredential(t *testing.T) { // INV-16, REQ-SEC-001
	r := newRig(t, rigOptions{})
	for name, header := range map[string]string{"none": "", "wrong": "Bearer " + credential + "x", "prefix": "Bearer " + credential[:10], "another scheme": "Basic " + base64.StdEncoding.EncodeToString([]byte("a:"+credential)),
		"lower case scheme": "bearer " + credential, "empty": "Bearer ", "the credential alone": credential} {
		res := r.directoryGet("usr_ops1", tenantA, header)
		if res.status != 401 || strings.Contains(res.body, "active") {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
	// the adapter with a wrong credential is told no, and never "in force"
	bad := r.newCore(0, func(context.Context) (string, error) { return "synthetic-wrong-credential", nil })
	if in, err := bad.InForce(context.Background(), tenantA, "usr_ops1"); in || !errors.Is(err, oidcidp.ErrUnavailable) {
		t.Fatalf("%v %v", in, err)
	}
}

func TestTheDirectoryRefusesWhatIsNotAQuestion(t *testing.T) { // INV-16
	r := newRig(t, rigOptions{})
	h := "Bearer " + credential
	if res := r.directoryGet("usr_ops1", "ten_unknown", h); res.status != 404 {
		t.Errorf("an unknown tenant: %d %s", res.status, res.body)
	}
	if res := r.directoryGet("usr_ops1", "", h); res.status != 400 {
		t.Errorf("no tenant: %d", res.status)
	}
	for _, sub := range []string{"..", "usr_ops1/extra", "usr%20ops1", "usr_ops1%0a", strings.Repeat("a", 200)} {
		if res := r.directoryGet(sub, tenantA, h); res.status != 400 && res.status != 404 {
			t.Errorf("subject %q: %d", sub, res.status)
		}
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req, _ := http.NewRequest(m, r.directory.URL+"/directory/usr_ops1?tenant_id="+tenantA, strings.NewReader("{}"))
		req.Header.Set("Authorization", h)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 405 {
			t.Errorf("%s: %d", m, res.StatusCode)
		}
	}
	// the directory listener does not serve the console's endpoints, and the console's listener does not answer the directory
	if res := r.directoryGetAt(r.console.URL, "usr_ops1", tenantA, h); res.status != 404 {
		t.Errorf("the console's listener answered a directory question: %d", res.status)
	}
	if res := get(t, r.directory.URL+"/authorize"); res != 404 {
		t.Errorf("the directory's listener served /authorize: %d", res)
	}
}

func TestADirectoryThatCannotTellRefusesAndNeverGuesses(t *testing.T) { // INV-16, INV-17
	t.Run("down", func(t *testing.T) {
		r := newRig(t, rigOptions{})
		r.directory.Close()
		if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); in || !errors.Is(err, oidcidp.ErrUnavailable) {
			t.Fatalf("%v %v", in, err)
		}
	})
	t.Run("slow", func(t *testing.T) {
		r := newRig(t, rigOptions{})
		release := r.hold()
		defer release()
		type result struct {
			in  bool
			err error
		}
		done := make(chan result, 1)
		go func() { in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); done <- result{in, err} }()
		select {
		case got := <-done: // the adapter's own bound on one question ended it while the directory was still held
			if got.in || !errors.Is(got.err, oidcidp.ErrUnavailable) {
				t.Fatalf("%v %v", got.in, got.err)
			}
		case <-time.After(10 * answerTimeout):
			t.Fatal("the adapter waited on a slow directory past its own bound")
		}
	})
	t.Run("the registry is unreadable", func(t *testing.T) {
		r := newRig(t, rigOptions{})
		if err := os.Remove(r.usersPath); err != nil {
			t.Fatal(err)
		}
		if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); in || err == nil {
			t.Fatalf("%v %v", in, err)
		}
		if res := r.directoryGet("usr_ops1", tenantA, "Bearer "+credential); res.status != 503 || strings.Contains(res.body, "active") { // it says it cannot tell: not "unknown tenant", not an answer
			t.Fatalf("%d %s", res.status, res.body)
		}
	})
	for name, doc := range map[string]string{
		"the registry is junk":               `{not json`,
		"the registry is not labelled":       strings.Replace(registry, `"SYNTHETIC"`, `"PRODUCTION"`, 1),
		"the registry has an unknown member": strings.Replace(registry, `"label"`, `"extra":1,"label"`, 1),
		"the registry repeats a person":      strings.Replace(registry, `"ten_synthB":{`, `"ten_synthB":{"usr_opsb1":{"name":"a","active":false,"groups":["ops"],"amr":["pwd"]},`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, rigOptions{})
			r.setRegistry(doc)
			if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); in || err == nil {
				t.Fatalf("%v %v", in, err)
			}
		})
	}
}

func TestAPersonWhoLeavesIsNotInForceOnceTheBoundOnReusePasses(t *testing.T) { // INV-17: the staleness bound is the adapter's, the answer is the service's
	r := newRig(t, rigOptions{maxAnswerAge: 5 * time.Second})
	if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); err != nil || !in {
		t.Fatalf("%v %v", in, err)
	}
	r.setRegistry(strings.Replace(registry, `"usr_ops1":{"name":"ops-one","active":true`, `"usr_ops1":{"name":"ops-one","active":false`, 1))
	r.clk.Advance(5 * time.Second) // at the bound the answer may still be reused
	if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); err != nil || !in {
		t.Fatalf("within the bound: %v %v", in, err)
	}
	r.clk.Advance(time.Second) // past it the provider is asked, and says no
	if in, err := r.core.InForce(context.Background(), tenantA, "usr_ops1"); err != nil || in {
		t.Fatalf("past the bound: %v %v", in, err)
	}
}

func TestAnInactiveAnswerIsNeverReused(t *testing.T) { // INV-17
	r := newRig(t, rigOptions{maxAnswerAge: 5 * time.Second})
	if in, _ := r.core.InForce(context.Background(), tenantA, "usr_gone1"); in {
		t.Fatal("in force")
	}
	r.setRegistry(strings.Replace(registry, `"usr_gone1":{"name":"left-the-company","active":false`, `"usr_gone1":{"name":"left-the-company","active":true`, 1))
	if in, err := r.core.InForce(context.Background(), tenantA, "usr_gone1"); err != nil || !in {
		t.Fatalf("a person who came back is asked about afresh: %v %v", in, err)
	}
}

func TestTheServiceRefusesToBuildOutsideTheTestAndBenchProfiles(t *testing.T) { // A2222: test and bench only
	for _, p := range []string{"", "production", "prod", "dev", "TEST", "bench ", "demo"} {
		if _, err := NewService(rigConfig(t, func(c *Config) { c.Profile = p })); err == nil {
			t.Errorf("profile %q accepted", p)
		}
	}
	for _, p := range []string{"test", "bench"} {
		if _, err := NewService(rigConfig(t, func(c *Config) { c.Profile = p })); err != nil {
			t.Errorf("profile %q refused: %v", p, err)
		}
	}
}

func TestTheServiceRefusesAnIncompleteOrUnsafeConfiguration(t *testing.T) { // AGENT-16: no defaults
	for name, mod := range map[string]func(*Config){
		"no issuer":                        func(c *Config) { c.Issuer = "" },
		"an issuer that is not absolute":   func(c *Config) { c.Issuer = "noema-poc-idp" },
		"no key id":                        func(c *Config) { c.Kid = "" },
		"no key":                           func(c *Config) { c.Key = nil },
		"a key of another curve":           func(c *Config) { c.Key, _ = ecdsa.GenerateKey(elliptic.P384(), rand.Reader) },
		"no credential":                    func(c *Config) { c.Credential = "" },
		"a short credential":               func(c *Config) { c.Credential = "short" },
		"no client":                        func(c *Config) { c.ClientID = "" },
		"no client secret":                 func(c *Config) { c.ClientSecret = "" },
		"no redirect":                      func(c *Config) { c.Redirects = nil },
		"a wildcard redirect":              func(c *Config) { c.Redirects = []string{"https://console.synthetic.invalid/*"} },
		"a redirect with a fragment":       func(c *Config) { c.Redirects = []string{redirectOne + "#x"} },
		"a relative redirect":              func(c *Config) { c.Redirects = []string{"/console/v1/login/callback"} },
		"a repeated redirect":              func(c *Config) { c.Redirects = []string{redirectOne, redirectOne} },
		"no groups claim":                  func(c *Config) { c.GroupsClaim = "" },
		"no registry":                      func(c *Config) { c.Users = nil },
		"no token lifetime":                func(c *Config) { c.IDTokenTTL = 0 },
		"a token lifetime over 15 minutes": func(c *Config) { c.IDTokenTTL = 16 * time.Minute },
		"no code lifetime":                 func(c *Config) { c.CodeTTL = 0 },
		"no bound on pending":              func(c *Config) { c.MaxPending = 0 },
		"no clock":                         func(c *Config) { c.Clock = nil },
	} {
		if _, err := NewService(rigConfig(t, mod)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func rigConfig(t *testing.T, mod func(*Config)) Config {
	t.Helper()
	r := newRig(t, rigOptions{})
	c := r.cfg
	mod(&c)
	return c
}

// signWith signs claims as a JWT of alg under kid with key. It is how a test makes a token the service itself would never issue.
func signWith(t *testing.T, key *ecdsa.PrivateKey, kidName, alg string, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding
	hb, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kidName})
	cb, _ := json.Marshal(claims)
	signing := enc.EncodeToString(hb) + "." + enc.EncodeToString(cb)
	if alg == "none" {
		return signing + "."
	}
	sum := sha256.Sum256([]byte(signing))
	rr, ss, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	rr.FillBytes(sig[:32])
	session.LowS(ss).FillBytes(sig[32:])
	return signing + "." + enc.EncodeToString(sig)
}

type answer struct {
	status      int
	ctype, body string
	cache       string
}

func (r *rig) directoryGet(sub, tenant, authorization string) answer {
	return r.directoryGetAt(r.directory.URL, sub, tenant, authorization)
}

func (r *rig) directoryGetAt(base, sub, tenant, authorization string) answer {
	r.t.Helper()
	u := base + "/directory/" + sub
	if tenant != "" {
		u += "?tenant_id=" + url.QueryEscape(tenant)
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	return answer{res.StatusCode, res.Header.Get("Content-Type"), string(body), res.Header.Get("Cache-Control")}
}

func get(t *testing.T, u string) int {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestEveryTokenTheServiceSignsCarriesTheLowSFormTheCoresOwnVerifierRequires(t *testing.T) { // A2138 (4): the issuer's tokens stay strict low-S
	r := newRig(t, rigOptions{})
	half := new(big.Int).Rsh(elliptic.P256().Params().N, 1)
	for i := 0; i < 64; i++ { // a high-S signature is as likely as not, so a signer that forgot the rule is caught with certainty for all practical purposes
		tok, err := r.issue()
		if err != nil {
			t.Fatal(err)
		}
		sig, err := base64.RawURLEncoding.DecodeString(strings.Split(tok, ".")[2])
		if err != nil || len(sig) != 64 || new(big.Int).SetBytes(sig[32:]).Cmp(half) > 0 {
			t.Fatalf("token %d: %v, len %d, high S", i, err, len(sig))
		}
	}
}
