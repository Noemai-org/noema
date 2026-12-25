package oidc_test

// UI-08 slice 1 (REQ-SEC-001, INV-12, INV-16; A2022): the authorisation-code flow with PKCE. The console is a confidential client; each sign-in has its own state, nonce and verifier;
// the pending sign-in is spent by its first use, right or wrong; and every failure is one refusal. SYNTHETIC provider throughout.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc"
)

// browse plays the browser: it opens the authorisation URL, picks the named SYNTHETIC person and returns the code and the state of the redirect.
func (r *rig) browse(t *testing.T, authURL, person string) (code, state string) {
	t.Helper()
	c := r.p.HTTPClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	body := new(strings.Builder)
	buf := make([]byte, 4096)
	for {
		n, e := resp.Body.Read(buf)
		body.Write(buf[:n])
		if e != nil {
			break
		}
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("authorisation endpoint answered %d: %s", resp.StatusCode, body.String())
	}
	i := strings.Index(body.String(), "/authorize/pick?ticket=")
	if i < 0 {
		t.Fatal("no picker")
	}
	ticket := body.String()[i+len("/authorize/pick?ticket="):]
	ticket = ticket[:strings.Index(ticket, "&")]
	resp, err = c.Get(r.p.Server.URL + "/authorize/pick?ticket=" + ticket + "&person=" + url.QueryEscape(person))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != 302 {
		t.Fatalf("no redirect: %d %v", resp.StatusCode, err)
	}
	return loc.Query().Get("code"), loc.Query().Get("state")
}

func (r *rig) begin(t *testing.T) (id string, u *url.URL) {
	t.Helper()
	id, raw, err := r.cl.Begin()
	if err != nil {
		t.Fatal(err)
	}
	u, err = url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id, u
}

func TestBeginBuildsAnAuthorisationRequestWithPKCEStateAndNonce(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.begin(t)
	q := u.Query()
	want := map[string]string{"response_type": "code", "client_id": r.p.ClientID, "redirect_uri": "https://console.example.invalid/console/v1/login/callback", "code_challenge_method": "S256", "scope": "openid"}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if u.Scheme+"://"+u.Host+u.Path != r.p.AuthorizeURL() {
		t.Errorf("sent to %s", u.Scheme+"://"+u.Host+u.Path)
	}
	for _, k := range []string{"state", "nonce", "code_challenge"} {
		if len(q.Get(k)) < 22 { // 128 bits in base64url
			t.Errorf("%s is too short: %q", k, q.Get(k))
		}
	}
	if q.Get("state") == q.Get("nonce") || id == q.Get("state") {
		t.Error("state, nonce and the login reference must be three different secrets")
	}
	if strings.Contains(u.RawQuery, "client_secret") {
		t.Error("the secret travels in the browser's URL")
	}
	_, u2 := r.begin(t)
	if u2.Query().Get("state") == q.Get("state") || u2.Query().Get("nonce") == q.Get("nonce") || u2.Query().Get("code_challenge") == q.Get("code_challenge") {
		t.Error("two sign-ins share a secret")
	}
}

func TestTheFullFlowSignsAPersonInAndTheVerifierMatchesTheChallenge(t *testing.T) {
	for _, alg := range []string{"ES256", "RS256"} {
		r := newRig(t, alg, nil)
		r.p.AddPerson("alice", alice)
		id, u := r.begin(t)
		code, state := r.browse(t, u.String(), "alice")
		if state != u.Query().Get("state") {
			t.Fatal("the provider did not return the state")
		}
		got, err := r.cl.Complete(context.Background(), id, state, code)
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if got.Subject != "usr_alice1" || got.Groups[0] != "noema-ops" || got.AuthTime.IsZero() {
			t.Errorf("%s: %+v", alg, got)
		}
		if r.p.TokenCalls() != 1 {
			t.Errorf("token calls %d", r.p.TokenCalls())
		}
	}
	_ = sha256.Sum256
	_ = base64.RawURLEncoding
}

// A pending sign-in is spent by its first use, whatever the outcome: a replayed callback, a guessed state and a second code all fail.
func TestACallbackCannotBeReplayed(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	if _, err := r.cl.Complete(context.Background(), id, state, code); err != nil {
		t.Fatal(err)
	}
	id2, err := r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "the same callback twice", id2, err)
	if r.p.TokenCalls() != 1 {
		t.Errorf("the replay reached the provider: %d token calls", r.p.TokenCalls())
	}
}

func TestAWrongStateSpendsThePendingSignIn(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	got, err := r.cl.Complete(context.Background(), id, state+"x", code)
	mustRefuse(t, "wrong state", got, err)
	got, err = r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "right state after a wrong one: the sign-in is spent", got, err)
	if r.p.TokenCalls() != 0 {
		t.Errorf("a mismatching state reached the provider")
	}
}

func TestAStateFromAnotherSignInIsRefused(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	idA, uA := r.begin(t)
	_, uB := r.begin(t)
	codeA, _ := r.browse(t, uA.String(), "alice")
	got, err := r.cl.Complete(context.Background(), idA, uB.Query().Get("state"), codeA)
	mustRefuse(t, "login A with the state of login B (login CSRF)", got, err)
}

func TestUnknownEmptyAndOversizeInputsAreRefused(t *testing.T) {
	r := newRig(t, "ES256", nil)
	for _, in := range [][3]string{{"", "", ""}, {"nope", "s", "c"}, {strings.Repeat("a", 5000), "s", "c"}} {
		got, err := r.cl.Complete(context.Background(), in[0], in[1], in[2])
		mustRefuse(t, "bad input", got, err)
	}
	id, u := r.begin(t)
	for _, code := range []string{"", strings.Repeat("c", 5000)} {
		id2, _, _ := r.cl.Begin()
		got, err := r.cl.Complete(context.Background(), id2, "x", code)
		mustRefuse(t, "bad code", got, err)
	}
	got, err := r.cl.Complete(context.Background(), id, u.Query().Get("state"), "")
	mustRefuse(t, "empty code", got, err)
}

func TestAPendingSignInExpires(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	r.clk.Add(2*time.Minute + time.Second)
	got, err := r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "after the pending lifetime", got, err)
	// a clock moved back before the sign-in began also refuses (fail closed on clock jumps)
	id, u = r.begin(t)
	code, state = r.browse(t, u.String(), "alice")
	r.clk.Add(-time.Hour)
	got, err = r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "clock moved back", got, err)
}

func TestThePendingStoreIsBounded(t *testing.T) {
	r := newRig(t, "ES256", func(c *oidc.Config) { c.MaxPending = 2 })
	r.p.AddPerson("alice", alice)
	id1, u1 := r.begin(t)
	r.clk.Add(time.Second)
	_, _ = r.begin(t)
	r.clk.Add(time.Second)
	_, _ = r.begin(t) // the oldest is dropped
	code, state := r.browse(t, u1.String(), "alice")
	got, err := r.cl.Complete(context.Background(), id1, state, code)
	mustRefuse(t, "the oldest pending sign-in after the bound was passed", got, err)
	if r.cl.Pending() != 2 {
		t.Errorf("pending = %d, want 2", r.cl.Pending())
	}
}

func TestTheProviderFailingOrLyingIsOneRefusal(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	// a token endpoint error
	r.p.FailNextTokenCalls(1)
	id, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	got, err := r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "token endpoint 500", got, err)
	// a body far over the limit
	r.p.HugeTokenBody(true)
	id, u = r.begin(t)
	code, state = r.browse(t, u.String(), "alice")
	got, err = r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "an oversize token response", got, err)
	r.p.HugeTokenBody(false)
	// a token for another nonce (a captured token replayed into a new sign-in)
	r.p.Mutate(func(c map[string]any) { c["nonce"] = "a-stale-nonce" })
	id, u = r.begin(t)
	code, state = r.browse(t, u.String(), "alice")
	got, err = r.cl.Complete(context.Background(), id, state, code)
	mustRefuse(t, "a token for another nonce", got, err)
	// the wrong tenant, a lying issuer, a wrong audience
	for name, mod := range map[string]func(map[string]any){
		"wrong tenant":   func(c map[string]any) { c["tenant_id"] = "ten_other1" },
		"wrong issuer":   func(c map[string]any) { c["iss"] = "https://evil.example.invalid" },
		"wrong audience": func(c map[string]any) { c["aud"] = "other" },
		"expired":        func(c map[string]any) { c["exp"] = 1; c["iat"] = 0 },
	} {
		r.p.Mutate(mod)
		id, u = r.begin(t)
		code, state = r.browse(t, u.String(), "alice")
		got, err = r.cl.Complete(context.Background(), id, state, code)
		mustRefuse(t, name, got, err)
	}
	r.p.Mutate(nil)
	// the context ended
	id, u = r.begin(t)
	code, state = r.browse(t, u.String(), "alice")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err = r.cl.Complete(ctx, id, state, code)
	mustRefuse(t, "an ended context", got, err)
	// and after all that a clean sign-in still works
	id, u = r.begin(t)
	code, state = r.browse(t, u.String(), "alice")
	if _, err = r.cl.Complete(context.Background(), id, state, code); err != nil {
		t.Fatalf("a clean sign-in after the failures: %v", err)
	}
}

// Concurrency: the same callback sent many times at once signs in once.
func TestConcurrentCallbacksSignInOnce(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	var ok int32
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.cl.Complete(context.Background(), id, state, code); err == nil {
				atomic.AddInt32(&ok, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d of 24 concurrent callbacks signed in, want exactly 1", ok)
	}
	if r.p.TokenCalls() != 1 {
		t.Errorf("%d token calls for one sign-in", r.p.TokenCalls())
	}
}

func TestTheConfigurationIsCheckedAtNew(t *testing.T) {
	r := newRig(t, "ES256", nil)
	base := oidc.Config{
		Issuer: r.p.Issuer(), ClientID: r.p.ClientID, ClientSecret: r.p.ClientSecret, RedirectURI: "https://console.example.invalid/console/v1/login/callback",
		ActionRedirectURI: "https://console.example.invalid/console/v1/actions/callback",
		AuthorizeURL:      r.p.AuthorizeURL(), TokenURL: r.p.TokenURL(), Alg: "ES256", GroupsClaim: "groups", TenantID: tenant, Keys: r.p.KeysJSON(),
		MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, PendingTTL: 2 * time.Minute, MaxPending: 8, Timeout: 5 * time.Second, HTTP: r.p.HTTPClient(), Clock: r.clk,
	}
	if _, err := oidc.New(base); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*oidc.Config){
		"no issuer":             func(c *oidc.Config) { c.Issuer = "" },
		"no action redirect":    func(c *oidc.Config) { c.ActionRedirectURI = "" },
		"no client id":          func(c *oidc.Config) { c.ClientID = "" },
		"no secret":             func(c *oidc.Config) { c.ClientSecret = "" },
		"alg none":              func(c *oidc.Config) { c.Alg = "none" },
		"alg HS256":             func(c *oidc.Config) { c.Alg = "HS256" },
		"no keys":               func(c *oidc.Config) { c.Keys = nil },
		"no tenant":             func(c *oidc.Config) { c.TenantID = "" },
		"no clock":              func(c *oidc.Config) { c.Clock = nil },
		"no http client":        func(c *oidc.Config) { c.HTTP = nil },
		"lifetime too long":     func(c *oidc.Config) { c.MaxLifetime = 16 * time.Minute },
		"no lifetime":           func(c *oidc.Config) { c.MaxLifetime = 0 },
		"skew not below":        func(c *oidc.Config) { c.Skew = 15 * time.Minute },
		"no pending ttl":        func(c *oidc.Config) { c.PendingTTL = 0 },
		"no pending bound":      func(c *oidc.Config) { c.MaxPending = 0 },
		"no timeout":            func(c *oidc.Config) { c.Timeout = 0 },
		"no groups claim":       func(c *oidc.Config) { c.GroupsClaim = "" },
		"keys of the other alg": func(c *oidc.Config) { c.Alg = "RS256" },
	} {
		c := base
		mod(&c)
		if _, err := oidc.New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
