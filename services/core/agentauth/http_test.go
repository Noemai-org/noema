package agentauth_test

// PGE-02, Mode 1 (design v3.4 8.3B, 8.3D): the authorization server's three public endpoints over the rules in this package: discovery, the pushed authorization request and the
// token endpoint. The browser leg (sign-in, consent) is the person's pages and is not here. Every refusal is one body, so a caller learns nothing from the difference.

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

type harness struct {
	auth  *agentauth.Authority
	srv   *httptest.Server
	agent *ecdsa.PrivateKey // the agent's published key
	dpop  *ecdsa.PrivateKey // the key the token is bound to
	now   time.Time
	srvd  *agentauth.Server
	block bool
	issue func(agentauth.Grant) (string, time.Duration, error)
	jti   int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{agent: newEC(t), dpop: newEC(t), now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	set, _ := agentauth.ParseJWKS(jwksOf("k1", &h.agent.PublicKey))
	h.srvd = agentauth.NewServer(agentauth.Config{RequestLifetime: time.Minute, CodeLifetime: time.Minute, MaxHeld: 1000}, agentauth.Vetting{Allow: func(agentauth.Client) error {
		if h.block {
			return agentauth.ErrAgentNotApproved
		}
		return nil
	}})
	h.issue = func(g agentauth.Grant) (string, time.Duration, error) {
		return "token-for-" + g.Person, 10 * time.Minute, nil
	}
	h.auth = &agentauth.Authority{
		Server: h.srvd, Issuer: issuer, Domain: "example.test", Name: "Example", Ops: ops(), Channels: chans(),
		Resolve: func(_ context.Context, id string) (agentauth.Client, agentauth.KeySet, error) {
			if id != agentID {
				return agentauth.Client{}, nil, agentauth.ErrRefused
			}
			c, err := agentauth.CheckClientMetadata(id, []byte(metadata))
			return c, set, err
		},
		Replay: agentauth.NewReplayCache(1000), Now: func() time.Time { return h.now },
		Cfg:   agentauth.HTTPConfig{AssertionMaxLife: 5 * time.Minute, Skew: 30 * time.Second, DPoPWindow: time.Minute},
		Issue: func(g agentauth.Grant) (string, time.Duration, error) { return h.issue(g) },
	}
	h.srv = httptest.NewServer(h.auth.Handler())
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) assertion(t *testing.T, mod func(map[string]any)) string {
	h.jti++
	c := map[string]any{"iss": agentID, "sub": agentID, "aud": issuer, "iat": h.now.Unix(), "exp": h.now.Add(time.Minute).Unix(), "jti": "a" + string(rune('0'+h.jti))}
	if mod != nil {
		mod(c)
	}
	return signES256(t, h.agent, map[string]any{"alg": "ES256", "kid": "k1", "typ": "JWT"}, c)
}

func (h *harness) proof(t *testing.T, path string, key *ecdsa.PrivateKey) string {
	h.jti++
	return signES256(t, key, map[string]any{"typ": "dpop+jwt", "alg": "ES256", "jwk": ecJWK(&key.PublicKey)}, map[string]any{"jti": "p" + string(rune('0'+h.jti)), "htm": "POST", "htu": issuer + path, "iat": h.now.Unix()})
}

func (h *harness) post(t *testing.T, path string, form url.Values, dpop string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("POST", h.srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if dpop != "" {
		req.Header.Set("DPoP", dpop)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func (h *harness) parForm(t *testing.T, mod func(url.Values)) url.Values {
	f := url.Values{"client_id": {agentID}, "response_type": {"code"}, "redirect_uri": {"https://agent.example/oauth/callback"}, "scope": {"orders:read"}, "state": {"st1"},
		"code_challenge": {challenge("verifier-one-verifier-one-verifier-one-verifier-12")}, "code_challenge_method": {"S256"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}, "client_assertion": {h.assertion(t, nil)}}
	if mod != nil {
		mod(f)
	}
	return f
}

func (h *harness) push(t *testing.T) string {
	code, body := h.post(t, "/par", h.parForm(t, nil), h.proof(t, "/par", h.dpop))
	if code != 201 {
		t.Fatalf("push: %d %v", code, body)
	}
	return body["request_uri"].(string)
}

func (h *harness) tokenForm(t *testing.T, code string, mod func(url.Values)) url.Values {
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"https://agent.example/oauth/callback"}, "client_id": {agentID},
		"code_verifier":         {"verifier-one-verifier-one-verifier-one-verifier-12"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}, "client_assertion": {h.assertion(t, nil)}}
	if mod != nil {
		mod(f)
	}
	return f
}

func TestDiscoveryIsServedAsJSONOnGETOnly(t *testing.T) { // E51
	h := newHarness(t)
	resp, err := http.Get(h.srv.URL + "/.well-known/poppy.json")
	if err != nil || resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("%v %v", err, resp)
	}
	resp.Body.Close()
	resp, _ = http.Post(h.srv.URL+"/.well-known/poppy.json", "application/json", strings.NewReader("{}"))
	if resp.StatusCode != 405 {
		t.Fatalf("POST gave %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestAPushedRequestFromAnApprovedAgentWithAProvedKeyIsAccepted(t *testing.T) { // E50
	h := newHarness(t)
	code, body := h.post(t, "/par", h.parForm(t, nil), h.proof(t, "/par", h.dpop))
	if code != 201 || !strings.HasPrefix(body["request_uri"].(string), "urn:ietf:params:oauth:request_uri:") || body["expires_in"] == nil {
		t.Fatalf("%d %v", code, body)
	}
}

func TestEveryRefusedPushedRequestGivesTheSameBody(t *testing.T) { // E50: the agent learns nothing from the difference
	h := newHarness(t)
	cases := map[string]func(*harness) (url.Values, string){
		"bad assertion": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("client_assertion", "a.b.c") }), h.proof(t, "/par", h.dpop)
		},
		"wrong audience": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) {
				f.Set("client_assertion", h.assertion(t, func(c map[string]any) { c["aud"] = "https://other.example" }))
			}), h.proof(t, "/par", h.dpop)
		},
		"unknown client": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("client_id", "https://nobody.example/agent.json") }), h.proof(t, "/par", h.dpop)
		},
		"no DPoP proof":         func(h *harness) (url.Values, string) { return h.parForm(t, nil), "" },
		"proof for another url": func(h *harness) (url.Values, string) { return h.parForm(t, nil), h.proof(t, "/token", h.dpop) },
		"redirect not listed": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("redirect_uri", "https://agent.example/x") }), h.proof(t, "/par", h.dpop)
		},
		"plain pkce": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("code_challenge_method", "plain") }), h.proof(t, "/par", h.dpop)
		},
		"not a code request": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("response_type", "token") }), h.proof(t, "/par", h.dpop)
		},
		"wrong assertion type": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Set("client_assertion_type", "none") }), h.proof(t, "/par", h.dpop)
		},
		"blocked agent": func(h *harness) (url.Values, string) {
			h.block = true
			return h.parForm(t, nil), h.proof(t, "/par", h.dpop)
		},
		"a client secret instead": func(h *harness) (url.Values, string) {
			return h.parForm(t, func(f url.Values) { f.Del("client_assertion"); f.Set("client_secret", "x") }), h.proof(t, "/par", h.dpop)
		},
	}
	var first string
	for name, mk := range cases {
		h.block = false
		form, dpop := mk(h)
		code, body := h.post(t, "/par", form, dpop)
		b, _ := json.Marshal(body)
		if code != 400 {
			t.Fatalf("%s: %d %s", name, code, b)
		}
		if first == "" {
			first = string(b)
		} else if string(b) != first {
			t.Fatalf("%s answers differently: %s against %s", name, b, first)
		}
	}
}

func TestAnAssertionCannotBeUsedTwice(t *testing.T) { // RFC 7523 section 3: jti
	h := newHarness(t)
	a := h.assertion(t, nil)
	f := h.parForm(t, func(f url.Values) { f.Set("client_assertion", a) })
	if code, _ := h.post(t, "/par", f, h.proof(t, "/par", h.dpop)); code != 201 {
		t.Fatalf("first: %d", code)
	}
	if code, _ := h.post(t, "/par", f, h.proof(t, "/par", h.dpop)); code != 400 {
		t.Fatalf("a replayed assertion gave %d", code)
	}
}

func TestTheTokenEndpointRedeemsOnceForTheRightAgentAndKey(t *testing.T) { // E54
	h := newHarness(t)
	ru := h.push(t)
	p, err := h.srvd.Open(ru, agentID, h.now)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := h.srvd.IssueCode(p, "work.person:P1", h.now)
	status, body := h.post(t, "/token", h.tokenForm(t, code, nil), h.proof(t, "/token", h.dpop))
	if status != 200 || body["access_token"] != "token-for-work.person:P1" || body["token_type"] != "DPoP" || body["expires_in"] == nil {
		t.Fatalf("%d %v", status, body)
	}
	if status, _ := h.post(t, "/token", h.tokenForm(t, code, nil), h.proof(t, "/token", h.dpop)); status != 400 {
		t.Fatalf("a replayed code gave %d", status)
	}
}

func TestTheTokenEndpointRefusesAnotherKeyAnotherVerifierAndNoIssuer(t *testing.T) { // E54
	for name, mk := range map[string]func(*harness, string) (url.Values, string){
		"a different DPoP key": func(h *harness, c string) (url.Values, string) {
			return h.tokenForm(t, c, nil), h.proof(t, "/token", newEC(t))
		},
		"no DPoP proof": func(h *harness, c string) (url.Values, string) { return h.tokenForm(t, c, nil), "" },
		"wrong verifier": func(h *harness, c string) (url.Values, string) {
			return h.tokenForm(t, c, func(f url.Values) { f.Set("code_verifier", "another-verifier-another-verifier-another-verifier-1") }), h.proof(t, "/token", h.dpop)
		},
		"another grant type": func(h *harness, c string) (url.Values, string) {
			return h.tokenForm(t, c, func(f url.Values) { f.Set("grant_type", "password") }), h.proof(t, "/token", h.dpop)
		},
		"an unsigned client": func(h *harness, c string) (url.Values, string) {
			return h.tokenForm(t, c, func(f url.Values) { f.Set("client_assertion", "a.b.c") }), h.proof(t, "/token", h.dpop)
		},
	} {
		h := newHarness(t)
		p, _ := h.srvd.Open(h.push(t), agentID, h.now)
		code, _ := h.srvd.IssueCode(p, "work.person:P1", h.now)
		form, dpop := mk(h, code)
		if status, body := h.post(t, "/token", form, dpop); status != 400 || body["access_token"] != nil {
			t.Fatalf("%s: %d %v", name, status, body)
		}
	}
	h := newHarness(t)
	h.auth.Issue = nil // A2305: no token is issued until the Steward commits the signing identity
	p, _ := h.srvd.Open(h.push(t), agentID, h.now)
	code, _ := h.srvd.IssueCode(p, "work.person:P1", h.now)
	if status, body := h.post(t, "/token", h.tokenForm(t, code, nil), h.proof(t, "/token", h.dpop)); status == 200 || body["access_token"] != nil {
		t.Fatalf("a token came out with no issuer configured: %d %v", status, body)
	}
}

func TestAnUnconfiguredAuthorityRefusesToServe(t *testing.T) { // AGENT-16
	h := newHarness(t)
	h.auth.Cfg = agentauth.HTTPConfig{}
	if code, _ := h.post(t, "/par", h.parForm(t, nil), h.proof(t, "/par", h.dpop)); code == 201 {
		t.Fatal("served with no configured lifetimes")
	}
}

func TestAValidAssertionPlusAClientSecretIsRefused(t *testing.T) { // the agent authenticates with its key only
	h := newHarness(t)
	f := h.parForm(t, func(f url.Values) { f.Set("client_secret", "x") })
	if code, _ := h.post(t, "/par", f, h.proof(t, "/par", h.dpop)); code != 400 {
		t.Fatalf("%d", code)
	}
}

func TestADPoPProofCannotBeUsedTwice(t *testing.T) { // RFC 9449 section 11.1
	h := newHarness(t)
	p := h.proof(t, "/par", h.dpop)
	if code, _ := h.post(t, "/par", h.parForm(t, nil), p); code != 201 {
		t.Fatalf("first: %d", code)
	}
	if code, _ := h.post(t, "/par", h.parForm(t, nil), p); code != 400 {
		t.Fatalf("a replayed proof gave %d", code)
	}
}

func TestAScopeTheEnterpriseDoesNotOfferIsRefused(t *testing.T) { // E51
	h := newHarness(t)
	for _, s := range []string{"orders:delete", "orders:read poppy:browser-sign-in", ""} {
		f := h.parForm(t, func(f url.Values) { f.Set("scope", s) })
		if code, _ := h.post(t, "/par", f, h.proof(t, "/par", h.dpop)); code != 400 {
			t.Fatalf("scope %q gave %d", s, code)
		}
	}
}

// SR finding on noema#2107: an unauthenticated caller must not be able to fill the replay cache. A failed client check refuses before the DPoP proof is looked at or remembered.
func TestAFailedClientCheckLeavesNothingInTheReplayCache(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/token", "/par"} {
		for i := 0; i < 5; i++ {
			form := h.tokenForm(t, "code", func(f url.Values) { f.Set("client_assertion", "not.a.jwt") })
			if path == "/par" {
				form = h.parForm(t, func(f url.Values) { f.Set("client_assertion", "not.a.jwt") })
			}
			if code, _ := h.post(t, path, form, h.proof(t, path, h.dpop)); code != 400 {
				t.Fatalf("%s: %d", path, code)
			}
		}
	}
	if n := h.auth.Replay.Len(); n != 0 {
		t.Fatalf("%d entries were remembered for callers that failed the client check", n)
	}
}

func TestTheReplayCacheIsBoundedAndRefusesWhenFull(t *testing.T) {
	c := agentauth.NewReplayCache(3)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	exp := now.Add(time.Minute)
	for _, k := range []string{"a", "b", "c"} {
		if !c.First(k, exp, now) {
			t.Fatalf("%s refused", k)
		}
	}
	if c.First("d", exp, now) || c.Len() != 3 {
		t.Fatalf("a fourth live entry was remembered (%d)", c.Len())
	}
	if !c.First("d", exp.Add(time.Minute), exp.Add(time.Second)) || c.Len() != 1 {
		t.Fatalf("expired entries did not free room (%d)", c.Len())
	}
	if agentauth.NewReplayCache(0).First("x", exp, now) {
		t.Fatal("a cache of no size accepted an entry")
	}
}
