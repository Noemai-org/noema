package main

// A2222 (REQ-SEC-001, REQ-API-004; INV-12, INV-16; A2022, A2029, A2138 (2) and (3)): the console's side of the login service. The authorisation code flow with PKCE is run over real HTTP, and the ID
// token that comes back is judged by the core's own adapter (edge/oidcidp) configured for the console's client as its audience, so no verifier in these tests is a copy. Exact redirect match,
// one fixed algorithm, `amr`, `auth_time` and `nonce` are asserted on the token itself.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

// nn makes a nonce of a test's name: the service takes printable characters with no space.
func nn(s string) string {
	return regexp.MustCompile(`[^A-Za-z0-9]+`).ReplaceAllString(s, "-")
}

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type pkce struct{ verifier, challenge string }

func newPKCE(t *testing.T) pkce {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	v := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(v))
	return pkce{v, base64.RawURLEncoding.EncodeToString(sum[:])}
}

type reply struct {
	status int
	header http.Header
	body   string
}

func (r *rig) do(req *http.Request) reply {
	r.t.Helper()
	res, err := noRedirect.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return reply{res.StatusCode, res.Header, string(b)}
}

func (r *rig) authorizeQuery(p pkce, state, nonce string) url.Values {
	return url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectOne}, "scope": {"openid"}, "state": {state}, "nonce": {nonce},
		"code_challenge": {p.challenge}, "code_challenge_method": {"S256"}}
}

func (r *rig) authorize(q url.Values) reply {
	r.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, r.console.URL+"/authorize?"+q.Encode(), nil)
	return r.do(req)
}

var hrefRe = regexp.MustCompile(`href="([^"]+)"`)

// pickLink is the picker page's link for a person of a tenant.
func pickLink(t *testing.T, page, tenant, subject string) string {
	t.Helper()
	for _, m := range hrefRe.FindAllStringSubmatch(page, -1) {
		l := html.UnescapeString(m[1])
		if strings.Contains(l, url.QueryEscape(tenant+"/"+subject)) {
			return l
		}
	}
	return ""
}

func (r *rig) pick(link string) reply {
	r.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, r.console.URL+link, nil)
	return r.do(req)
}

func (r *rig) exchange(code, verifier, redirect string, mod func(*http.Request)) reply {
	r.t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier}}
	req, _ := http.NewRequest(http.MethodPost, r.console.URL+"/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret))
	if mod != nil {
		mod(req)
	}
	return r.do(req)
}

// signIn runs the flow up to the code for a person and returns the code with the PKCE pair and the nonce.
func (r *rig) signIn(tenant, subject, state, nonce string) (code string, p pkce) {
	r.t.Helper()
	p = newPKCE(r.t)
	page := r.authorize(r.authorizeQuery(p, state, nonce))
	if page.status != 200 {
		r.t.Fatalf("authorize: %d %s", page.status, page.body)
	}
	link := pickLink(r.t, page.body, tenant, subject)
	if link == "" {
		r.t.Fatalf("no link for %s/%s in %s", tenant, subject, page.body)
	}
	red := r.pick(link)
	if red.status != http.StatusFound {
		r.t.Fatalf("pick: %d %s", red.status, red.body)
	}
	u, err := url.Parse(red.header.Get("Location"))
	if err != nil || u.Query().Get("state") != state || u.Query().Get("code") == "" {
		r.t.Fatalf("redirect %q", red.header.Get("Location"))
	}
	return u.Query().Get("code"), p
}

// idToken is the ID token of a successful exchange.
func idToken(t *testing.T, rep reply) string {
	t.Helper()
	if rep.status != 200 {
		t.Fatalf("exchange: %d %s", rep.status, rep.body)
	}
	var out struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal([]byte(rep.body), &out); err != nil || out.IDToken == "" {
		t.Fatalf("%v %s", err, rep.body)
	}
	return out.IDToken
}

// consoleSide is the core's adapter configured as the console's client: the one place these tests judge an ID token.
func (r *rig) consoleSide(tenants ...string) *oidcidp.Authority {
	r.t.Helper()
	if len(tenants) == 0 {
		tenants = []string{tenantA, tenantB}
	}
	dir, err := oidcidp.NewHTTPDirectory(r.directory.URL+"/directory", nil, func(context.Context) (string, error) { return credential, nil })
	if err != nil {
		r.t.Fatal(err)
	}
	roles := roleOf
	a, err := oidcidp.New(oidcidp.Config{Issuer: issuerURL, Audience: clientID, Alg: "ES256", Tenants: tenants, MaxLifetime: session.CeilingLifetime, Skew: 30 * time.Second, Clock: r.clk,
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: groupsClaim, Roles: roles}, Directory: dir, MaxAnswerAge: 0, AnswerTimeout: answerTimeout})
	if err != nil {
		r.t.Fatal(err)
	}
	if err := a.LoadKeys(r.svc.KeysDocument()); err != nil {
		r.t.Fatal(err)
	}
	return a
}

func TestTheConsoleSignsInByTheCodeFlowWithPKCEAndGetsAnIDTokenTheCoresAdapterAccepts(t *testing.T) { // REQ-SEC-001, A2138 (2)
	r := newRig(t, rigOptions{})
	page := r.authorize(r.authorizeQuery(newPKCE(t), "state-1", "nonce-1"))
	if page.status != 200 || !strings.HasPrefix(page.header.Get("Content-Type"), "text/html") || !strings.Contains(page.body, "SYNTHETIC") {
		t.Fatalf("%d %q", page.status, page.header.Get("Content-Type"))
	}
	if strings.Contains(page.body, "left-the-company") || strings.Contains(page.body, "usr_gone1") {
		t.Fatal("a person who is not active is offered")
	}
	code, p := r.signIn(tenantA, "usr_ops1", "state-2", "nonce-2")
	pickedAt := r.clk.Now()
	r.clk.Advance(10 * time.Second)
	exchangedAt := r.clk.Now()
	rep := r.exchange(code, p.verifier, redirectOne, nil)
	tok := idToken(t, rep)
	if rep.header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(rep.header.Get("Content-Type"), "application/json") {
		t.Fatalf("%v", rep.header)
	}
	c := claimsOf(t, tok)
	want := map[string]any{"iss": issuerURL, "aud": clientID, "sub": "usr_ops1", "nonce": "nonce-2", "tenant_id": tenantA, "iat": float64(exchangedAt.Unix()), "exp": float64(exchangedAt.Add(idTokenTTL).Unix()),
		"auth_time": float64(pickedAt.Unix())}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("%s: %v, want %v", k, c[k], v)
		}
	}
	if g, _ := json.Marshal(c[groupsClaim]); string(g) != `["ops"]` {
		t.Errorf("groups: %s", g)
	}
	if a, _ := json.Marshal(c["amr"]); string(a) != `["pwd","otp"]` {
		t.Errorf("amr: %s", a)
	}
	if len(c) != len(want)+2 {
		t.Errorf("the token carries claims beyond the ones the console reads: %v", c)
	}
	hdr, _ := base64.RawURLEncoding.DecodeString(strings.Split(tok, ".")[0])
	if string(hdr) != `{"alg":"ES256","kid":"`+kid+`","typ":"JWT"}` && !sameJSON(hdr, map[string]any{"alg": "ES256", "kid": kid, "typ": "JWT"}) {
		t.Errorf("header %s", hdr)
	}
	pr, err := r.consoleSide().Authenticate(context.Background(), tok)
	if err != nil || pr.ID != "usr_ops1" || pr.Tenant != tenantA || pr.Role != session.RoleOps {
		t.Fatalf("the core's adapter, as the console's client, refused it: %v %+v", err, pr)
	}
}

func sameJSON(raw []byte, want map[string]any) bool {
	var got map[string]any
	if json.Unmarshal(raw, &got) != nil || len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

func TestEachRegisteredRedirectAddressWorksAndNoOtherDoes(t *testing.T) { // A2138 (3): exact registered match, no wildcard
	r := newRig(t, rigOptions{})
	for _, ok := range []string{redirectOne, redirectTwo} {
		p := newPKCE(t)
		q := r.authorizeQuery(p, "s", nn("n-"+ok))
		q.Set("redirect_uri", ok)
		page := r.authorize(q)
		if page.status != 200 {
			t.Fatalf("%s: %d", ok, page.status)
		}
		red := r.pick(pickLink(t, page.body, tenantA, "usr_ops1"))
		if !strings.HasPrefix(red.header.Get("Location"), ok+"?") {
			t.Fatalf("%s: sent to %q", ok, red.header.Get("Location"))
		}
	}
	for name, bad := range map[string]string{
		"a trailing slash":    redirectOne + "/",
		"an added query":      redirectOne + "?x=1",
		"an empty query":      redirectOne + "?",
		"a fragment":          redirectOne + "#f",
		"another host":        "https://evil.synthetic.invalid/console/v1/login/callback",
		"a host that extends": "https://console.synthetic.invalid.evil.invalid/console/v1/login/callback",
		"a user":              "https://u@console.synthetic.invalid/console/v1/login/callback",
		"plain http":          "http://console.synthetic.invalid/console/v1/login/callback",
		"upper case":          strings.ToUpper(redirectOne),
		"a longer path":       redirectOne + "/x",
		"a prefix":            "https://console.synthetic.invalid/console",
		"an encoded path":     "https://console.synthetic.invalid/console/v1/login/%63allback",
		"a dot segment":       "https://console.synthetic.invalid/console/v1/../v1/login/callback",
		"a space":             redirectOne + " ",
		"nothing":             "",
	} {
		q := r.authorizeQuery(newPKCE(t), "s", nn("n-"+name))
		q.Set("redirect_uri", bad)
		rep := r.authorize(q)
		if rep.status != 400 || rep.header.Get("Location") != "" || len(hrefRe.FindAllString(rep.body, -1)) != 0 {
			t.Errorf("%s: %d, Location %q — an invalid redirect address must be answered with an error and never followed", name, rep.status, rep.header.Get("Location"))
		}
	}
	q := r.authorizeQuery(newPKCE(t), "s", "n-twice") // the parameter given twice: the service may not choose between them
	body := q.Encode() + "&redirect_uri=" + url.QueryEscape("https://evil.synthetic.invalid/x")
	req, _ := http.NewRequest(http.MethodGet, r.console.URL+"/authorize?"+body, nil)
	if rep := r.do(req); rep.status != 400 {
		t.Errorf("a repeated parameter: %d", rep.status)
	}
}

func TestTheAuthorizeRequestMustBeCompleteAndPKCEIsS256Only(t *testing.T) { // REQ-SEC-001
	r := newRig(t, rigOptions{})
	p := newPKCE(t)
	if rep := r.authorize(r.authorizeQuery(p, "state", "nonce-control")); rep.status != 200 { // the unmodified request is good, so each refusal below is for its change
		t.Fatalf("the control request: %d %s", rep.status, rep.body)
	}
	for name, mod := range map[string]func(url.Values){
		"the implicit flow":               func(q url.Values) { q.Set("response_type", "token") },
		"another client":                  func(q url.Values) { q.Set("client_id", "someone-else") },
		"no scope":                        func(q url.Values) { q.Del("scope") },
		"a scope without openid":          func(q url.Values) { q.Set("scope", "profile") },
		"no state":                        func(q url.Values) { q.Del("state") },
		"a long state":                    func(q url.Values) { q.Set("state", strings.Repeat("s", 129)) },
		"no nonce":                        func(q url.Values) { q.Del("nonce") },
		"a long nonce":                    func(q url.Values) { q.Set("nonce", strings.Repeat("n", 129)) },
		"no challenge":                    func(q url.Values) { q.Del("code_challenge") },
		"the plain method":                func(q url.Values) { q.Set("code_challenge_method", "plain") },
		"no method":                       func(q url.Values) { q.Del("code_challenge_method") },
		"a challenge that is short":       func(q url.Values) { q.Set("code_challenge", "abc") },
		"a challenge of other characters": func(q url.Values) { q.Set("code_challenge", strings.Repeat("!", 43)) },
		"a prompt for none":               func(q url.Values) { q.Set("prompt", "none") },
	} {
		q := r.authorizeQuery(p, "state", nn("nonce-"+name))
		mod(q)
		if rep := r.authorize(q); rep.status != 400 {
			t.Errorf("%s: %d", name, rep.status)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, r.console.URL+"/authorize", strings.NewReader(r.authorizeQuery(p, "s", "n-post").Encode()))
	if rep := r.do(req); rep.status != 405 {
		t.Errorf("POST: %d", rep.status)
	}
}

func TestACodeIsExchangedOnceWithTheSameRedirectAndTheRightVerifier(t *testing.T) { // REQ-SEC-001: PKCE, single use, redirect binding
	r := newRig(t, rigOptions{})
	t.Run("a second exchange", func(t *testing.T) {
		code, p := r.signIn(tenantA, "usr_ops1", "s", "n-single")
		idToken(t, r.exchange(code, p.verifier, redirectOne, nil))
		if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 400 || !strings.Contains(rep.body, "invalid_grant") {
			t.Fatalf("%d %s", rep.status, rep.body)
		}
	})
	for name, args := range map[string][2]string{"a wrong verifier": {"wrong-verifier-" + strings.Repeat("x", 30), redirectOne}, "another redirect address": {"", redirectTwo}, "an altered redirect address": {"", redirectOne + "/"}} {
		t.Run(name, func(t *testing.T) {
			code, p := r.signIn(tenantA, "usr_ops1", "s", nn("n-"+name))
			v := args[0]
			if v == "" {
				v = p.verifier
			}
			if rep := r.exchange(code, v, args[1], nil); rep.status != 400 || strings.Contains(rep.body, "id_token") {
				t.Fatalf("%d %s", rep.status, rep.body)
			}
			// the code is spent by the first use, right or wrong: the right call after it fails too
			if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 400 {
				t.Fatalf("a spent code was honoured: %d", rep.status)
			}
		})
	}
	t.Run("a code of nobody", func(t *testing.T) {
		if rep := r.exchange("not-a-code", newPKCE(t).verifier, redirectOne, nil); rep.status != 400 {
			t.Fatalf("%d", rep.status)
		}
	})
	t.Run("the grant type", func(t *testing.T) {
		code, p := r.signIn(tenantA, "usr_ops1", "s", "n-grant")
		rep := r.exchange(code, p.verifier, redirectOne, func(q *http.Request) { // a body with another grant type
			q.Body = io.NopCloser(strings.NewReader(url.Values{"grant_type": {"password"}, "code": {code}, "redirect_uri": {redirectOne}, "code_verifier": {p.verifier}}.Encode()))
			q.ContentLength = -1
		})
		if rep.status != 400 {
			t.Fatalf("%d", rep.status)
		}
	})
}

func TestOnlyTheRegisteredClientMayExchangeACode(t *testing.T) { // REQ-SEC-001
	r := newRig(t, rigOptions{})
	for name, mod := range map[string]func(*http.Request){
		"no credentials":  func(q *http.Request) { q.Header.Del("Authorization") },
		"a wrong secret":  func(q *http.Request) { q.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret+"x")) },
		"another client":  func(q *http.Request) { q.SetBasicAuth(url.QueryEscape("someone-else"), url.QueryEscape(clientSecret)) }, // the right secret: only the client is wrong
		"a bearer header": func(q *http.Request) { q.Header.Set("Authorization", "Bearer "+clientSecret) },
		"the secret in a form": func(q *http.Request) {
			q.Header.Del("Authorization")
			q.Body = io.NopCloser(strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "client_secret": {clientSecret}}.Encode()))
			q.ContentLength = -1
		},
	} {
		code, p := r.signIn(tenantA, "usr_ops1", "s", nn("n-client-"+name))
		rep := r.exchange(code, p.verifier, redirectOne, mod)
		if rep.status != 401 || strings.Contains(rep.body, "id_token") {
			t.Errorf("%s: %d %s", name, rep.status, rep.body)
		}
		// a refused client does not spend the code of a client that never asked? the code stays redeemable by the right client
		if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 200 {
			t.Errorf("%s: a refused caller spent the code of the console: %d", name, rep.status)
		}
	}
	req, _ := http.NewRequest(http.MethodGet, r.console.URL+"/token", nil)
	if rep := r.do(req); rep.status != 405 {
		t.Errorf("GET /token: %d", rep.status)
	}
}

func TestTimesAreTheServicesClockAndNothingLivesLongerThanItsBound(t *testing.T) { // INV-21, REQ-SEC-001
	r := newRig(t, rigOptions{})
	t.Run("a code past its life", func(t *testing.T) {
		code, p := r.signIn(tenantA, "usr_ops1", "s", "n-code-old")
		r.clk.Advance(codeTTL + time.Second)
		if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 400 {
			t.Fatalf("%d", rep.status)
		}
	})
	t.Run("a code at its life", func(t *testing.T) {
		code, p := r.signIn(tenantA, "usr_ops1", "s", "n-code-edge")
		r.clk.Advance(codeTTL)
		idToken(t, r.exchange(code, p.verifier, redirectOne, nil))
	})
	t.Run("a ticket past its life", func(t *testing.T) {
		p := newPKCE(t)
		page := r.authorize(r.authorizeQuery(p, "s", "n-ticket-old"))
		link := pickLink(t, page.body, tenantA, "usr_ops1")
		r.clk.Advance(codeTTL + time.Second)
		if rep := r.pick(link); rep.status != 400 {
			t.Fatalf("%d", rep.status)
		}
	})
	t.Run("an ID token that the adapter judges expired", func(t *testing.T) {
		code, p := r.signIn(tenantA, "usr_ops1", "s", "n-token-old")
		tok := idToken(t, r.exchange(code, p.verifier, redirectOne, nil))
		r.clk.Advance(idTokenTTL + time.Minute)
		if _, err := r.consoleSide().Authenticate(context.Background(), tok); err == nil {
			t.Fatal("an expired ID token was accepted")
		}
	})
}

func TestANonceIsNotAcceptedTwiceWithinTheLifeOfTheTokenItWouldBear(t *testing.T) { // REQ-SEC-001: a replayed nonce is refused
	r := newRig(t, rigOptions{})
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s", "nonce-replayed")); rep.status != 200 {
		t.Fatalf("%d", rep.status)
	}
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s2", "nonce-replayed")); rep.status != 400 {
		t.Fatalf("a replayed nonce: %d", rep.status)
	}
	r.clk.Advance(idTokenTTL + codeTTL + time.Second)
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s3", "nonce-replayed")); rep.status != 200 {
		t.Fatalf("after its memory ends: %d", rep.status)
	}
}

func TestWhatIsPendingIsBoundedAndNothingIsEvictedToMakeRoom(t *testing.T) { // INV-16: fail closed under load
	r := newRig(t, rigOptions{})
	var links []string
	for i := 0; i < maxPending; i++ {
		page := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-fill-"+string(rune('a'+i))))
		if page.status != 200 {
			t.Fatalf("%d: %d", i, page.status)
		}
		links = append(links, pickLink(t, page.body, tenantA, "usr_ops1"))
	}
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-over")); rep.status != http.StatusServiceUnavailable {
		t.Fatalf("over the bound: %d", rep.status)
	}
	if rep := r.pick(links[0]); rep.status != http.StatusFound { // the first is still good: nothing was evicted to make room
		t.Fatalf("an earlier sign-in was dropped: %d", rep.status)
	}
	r.clk.Advance(codeTTL + time.Second)
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-after")); rep.status != 200 {
		t.Fatalf("after expiry: %d", rep.status)
	}
}

func TestATicketIsPickedOnceAndOnlyForAPersonWhoIsActive(t *testing.T) { // INV-16, INV-17
	r := newRig(t, rigOptions{})
	page := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-ticket"))
	link := pickLink(t, page.body, tenantA, "usr_ops1")
	if rep := r.pick(link); rep.status != http.StatusFound {
		t.Fatalf("%d", rep.status)
	}
	if rep := r.pick(link); rep.status != 400 {
		t.Fatalf("a ticket picked twice: %d", rep.status)
	}
	page = r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-ticket2"))
	forged := strings.Replace(pickLink(t, page.body, tenantA, "usr_ops1"), url.QueryEscape(tenantA+"/usr_ops1"), url.QueryEscape(tenantA+"/usr_gone1"), 1)
	if rep := r.pick(forged); rep.status != 400 || rep.header.Get("Location") != "" {
		t.Fatalf("a person who left was signed in: %d", rep.status)
	}
	for _, who := range []string{tenantA + "/usr_nobody1", "ten_unknown/usr_ops1", "usr_ops1", "", tenantA + "/usr_opsb1"} {
		page = r.authorize(r.authorizeQuery(newPKCE(t), "s", nn("n-ticket-"+who)))
		l := strings.Replace(pickLink(t, page.body, tenantA, "usr_ops1"), url.QueryEscape(tenantA+"/usr_ops1"), url.QueryEscape(who), 1)
		if rep := r.pick(l); rep.status != 400 {
			t.Errorf("who=%q: %d", who, rep.status)
		}
	}
	if rep := r.pick("/authorize/pick?ticket=nothing&who=" + url.QueryEscape(tenantA+"/usr_ops1")); rep.status != 400 {
		t.Errorf("an unknown ticket: %d", rep.status)
	}
}

func TestAPersonWhoLeavesBetweenTheCodeAndTheExchangeGetsNoToken(t *testing.T) { // INV-17
	r := newRig(t, rigOptions{})
	code, p := r.signIn(tenantA, "usr_ops1", "s", "n-leaves")
	r.setRegistry(strings.Replace(registry, `"usr_ops1":{"name":"ops-one","active":true`, `"usr_ops1":{"name":"ops-one","active":false`, 1))
	if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 400 || strings.Contains(rep.body, "id_token") {
		t.Fatalf("%d %s", rep.status, rep.body)
	}
	r.setRegistry("{junk")
	code, p = r.signInWith(t, tenantA, "usr_appr1")
	if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status == 200 {
		t.Fatalf("a token was issued with no registry")
	}
}

// signInWith is signIn while the registry is unreadable at the picker: it restores the registry for the picker and breaks it again for the exchange.
func (r *rig) signInWith(t *testing.T, tenant, subject string) (string, pkce) {
	t.Helper()
	r.setRegistry(registry)
	code, p := r.signIn(tenant, subject, "s", "n-broken-registry")
	r.setRegistry("{junk")
	return code, p
}

func TestAPersonOfAnotherTenantGetsATokenOfThatTenantAndTheConsoleSideRefusesIt(t *testing.T) { // INV-12
	r := newRig(t, rigOptions{})
	code, p := r.signIn(tenantB, "usr_opsb1", "s", "n-other-tenant")
	tok := idToken(t, r.exchange(code, p.verifier, redirectOne, nil))
	if claimsOf(t, tok)["tenant_id"] != tenantB {
		t.Fatalf("%v", claimsOf(t, tok))
	}
	if _, err := r.consoleSide(tenantA).Authenticate(context.Background(), tok); err == nil {
		t.Fatal("a console of tenant A accepted a person of tenant B")
	}
}

func TestACodeIsSpentByExactlyOneOfManyConcurrentExchanges(t *testing.T) { // concurrency, replay
	r := newRig(t, rigOptions{})
	code, p := r.signIn(tenantA, "usr_ops1", "s", "n-race")
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status == 200 {
				mu.Lock()
				won++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if won != 1 {
		t.Fatalf("%d exchanges of one code succeeded", won)
	}
}

func TestBodiesAreBoundedAndEveryAnswerIsNotStored(t *testing.T) { // INV-16
	r := newRig(t, rigOptions{})
	req, _ := http.NewRequest(http.MethodPost, r.console.URL+"/token", strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {redirectOne}, "code_verifier": {newPKCE(t).verifier}, "code": {strings.Repeat("a", 1<<20)}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret))
	if rep := r.do(req); (rep.status != 400 && rep.status != 413) || !strings.Contains(rep.body, "invalid_request") { // refused for its size, not read as a code that is merely wrong
		t.Fatalf("a megabyte body: %d %s", rep.status, rep.body)
	}
	for _, path := range []string{"/authorize", "/token", "/jwks.json", "/nothing"} {
		req, _ := http.NewRequest(http.MethodGet, r.console.URL+path, nil)
		if rep := r.do(req); rep.header.Get("Cache-Control") != "no-store" && rep.status != 404 {
			t.Errorf("%s: Cache-Control %q", path, rep.header.Get("Cache-Control"))
		}
	}
}

func TestTheNoncesRememberedAreBoundedToWhatThePendingBoundCouldAdmit(t *testing.T) { // INV-16: fail closed, no unbounded memory
	r := newRig(t, rigOptions{})
	windows := int((idTokenTTL+codeTTL+codeTTL-1)/codeTTL) + 1
	for i := 0; i < maxPending*windows; i++ { // each sign-in is completed at once, so its slot is free again and only its nonce stays
		code, p := r.signIn(tenantA, "usr_ops1", "s", nn("n-bound-"+string(rune('A'+i/26))+string(rune('a'+i%26))))
		idToken(t, r.exchange(code, p.verifier, redirectOne, nil))
	}
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-one-too-many")); rep.status != http.StatusServiceUnavailable {
		t.Fatalf("a nonce beyond the bound: %d", rep.status)
	}
	r.clk.Advance(idTokenTTL + codeTTL + time.Second) // their memory ends and room is made by time alone
	if rep := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-after-the-memory")); rep.status != 200 {
		t.Fatalf("%d", rep.status)
	}
}

func TestAClockThatMovesBackwardsMakesWhatIsPendingExpiredNeverYoung(t *testing.T) { // INV-21: a wrong clock refuses
	back := &setClock{now: rigEpoch}
	r := newRig(t, rigOptions{tweak: func(c *Config) { c.Clock = back }})
	code, p := r.signIn(tenantA, "usr_ops1", "s", "n-back-code")
	back.Set(rigEpoch.Add(-time.Second))
	if rep := r.exchange(code, p.verifier, redirectOne, nil); rep.status != 400 {
		t.Fatalf("a code seen by a clock that went backwards: %d", rep.status)
	}
	back.Set(rigEpoch)
	page := r.authorize(r.authorizeQuery(newPKCE(t), "s", "n-back-ticket"))
	link := pickLink(t, page.body, tenantA, "usr_ops1")
	back.Set(rigEpoch.Add(-time.Second))
	if rep := r.pick(link); rep.status != 400 {
		t.Fatalf("a ticket seen by a clock that went backwards: %d", rep.status)
	}
}
