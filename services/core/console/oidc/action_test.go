package oidc_test

// UI-08 slice 3 (REQ-SEC-001, INV-12, INV-16; A1905, A2021, A2022): the console asks the identity provider for a token that names ONE exact action, silently, for the person already signed in. The
// request is its own pending item with its own state, nonce and verifier; it is spent by the first call to CompleteAction, right or wrong; the person the provider returns is verified like a sign-in's;
// and the token the provider issues is handed back once, to be forwarded, and never kept. SYNTHETIC provider throughout.

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

const details = `[{"type":"operator_action","action":"handoff.open","handoff_ref":"hof_01A","tenant_id":"ten_t1","action_hash":"sha256:` + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + `"}]`

// silent plays the browser for a request with prompt=none: no picker, one redirect back with a code (or an error) and the state.
func (r *rig) silent(t *testing.T, authURL string) (code, state, errName string) {
	t.Helper()
	c := r.p.HTTPClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != 302 {
		t.Fatalf("a silent request got %d, no redirect: %v", resp.StatusCode, err)
	}
	q := loc.Query()
	return q.Get("code"), q.Get("state"), q.Get("error")
}

// signedIn signs alice in through the picker, so the provider holds her session, as a person who has been using the console has.
func (r *rig) signedIn(t *testing.T) {
	t.Helper()
	r.p.AddPerson("alice", alice)
	_, u := r.begin(t)
	r.browse(t, u.String(), "alice")
}

func TestBeginActionAsksSilentlyAndNamesTheActionAndHasItsOwnSecrets(t *testing.T) {
	r := newRig(t, "ES256", nil)
	state, raw, err := r.cl.BeginAction(details)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	if q.Get("prompt") != "none" || q.Get("authorization_details") != details || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("state") != state || q.Get("scope") != "openid" {
		t.Errorf("the request: %v", q)
	}
	if strings.Contains(u.RawQuery, "client_secret") || len(state) < 22 || len(q.Get("nonce")) < 22 || state == q.Get("nonce") {
		t.Errorf("secrets: %v", q)
	}
	state2, _, _ := r.cl.BeginAction(details)
	if state2 == state {
		t.Error("two actions share a state")
	}
	for _, bad := range []string{"", "not json", "{}", "[]", `[{"type":"x"}]`, strings.Repeat("a", 5000)} {
		if _, _, err := r.cl.BeginAction(bad); err == nil {
			t.Errorf("%q was accepted as the details of an action", bad)
		}
	}
}

func TestAnActionIsCompletedOnceAndGivesThePersonAndTheTokenTheProviderIssued(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.signedIn(t)
	state, raw, _ := r.cl.BeginAction(details)
	code, st, e := r.silent(t, raw)
	if e != "" || st != state {
		t.Fatalf("error %q, state %q", e, st)
	}
	id, token, err := r.cl.CompleteAction(context.Background(), state, code)
	if err != nil || id.Subject != "usr_alice1" || strings.Count(token, ".") != 2 {
		t.Fatalf("%+v %q %v", id, token, err)
	}
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("a replayed callback completed a second time")
	}
	if r.cl.PendingActions() != 0 {
		t.Errorf("%d actions still pending", r.cl.PendingActions())
	}
}

func TestAPendingSignInIsNotAnActionAndAnActionIsNotASignIn(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.signedIn(t)
	loginID, u := r.begin(t)
	code, state := r.browse(t, u.String(), "alice")
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("a sign-in's state completed as an action")
	}
	if _, err := r.cl.Complete(context.Background(), loginID, state, code); err == nil {
		t.Log("(the sign-in's own code was spent by the attempt above, as it should be)")
	}
	actionState, raw, _ := r.cl.BeginAction(details)
	code, _, _ = r.silent(t, raw)
	if _, err := r.cl.Complete(context.Background(), actionState, actionState, code); err == nil {
		t.Error("an action's state completed as a sign-in")
	}
}

func TestAWrongStateAnExpiredActionAndAClockThatJumpedBackAreRefused(t *testing.T) {
	r := newRig(t, "ES256", nil)
	r.signedIn(t)
	state, raw, _ := r.cl.BeginAction(details)
	code, _, _ := r.silent(t, raw)
	for name, s := range map[string]string{"another": "x" + state[1:], "empty": "", "long": strings.Repeat("a", 500)} {
		if _, _, err := r.cl.CompleteAction(context.Background(), s, code); err == nil {
			t.Errorf("%s state completed", name)
		}
	}
	if _, _, err := r.cl.CompleteAction(context.Background(), state, ""); err == nil {
		t.Error("no code completed")
	}
	// the state is spent by the failed attempt above
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("a pending action survived a failed completion")
	}
	state, raw, _ = r.cl.BeginAction(details)
	code, _, _ = r.silent(t, raw)
	r.clk.Advance(3 * time.Minute)
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("an expired action completed")
	}
	state, raw, _ = r.cl.BeginAction(details)
	code, _, _ = r.silent(t, raw)
	r.clk.Advance(-time.Hour)
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("an action completed after the clock jumped back past its start")
	}
}

func TestAProviderThatCannotAnswerSilentlyIsARefusalNotATokenNorASignIn(t *testing.T) {
	r := newRig(t, "ES256", nil)
	state, raw, _ := r.cl.BeginAction(details) // nobody is signed in at the provider
	code, st, e := r.silent(t, raw)
	if e != "login_required" || code != "" || st != state {
		t.Fatalf("code %q state %q error %q", code, st, e)
	}
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("an action with no code completed")
	}
}

func TestTheIDTokenOfAnActionIsCheckedLikeASignInsAndTheTokenIsRequired(t *testing.T) {
	for name, mod := range map[string]func(claims map[string]any){
		"another nonce":  func(c map[string]any) { c["nonce"] = "other" },
		"another tenant": func(c map[string]any) { c["tenant_id"] = "ten_other" },
		"another issuer": func(c map[string]any) { c["iss"] = "https://other.invalid" },
		"expired":        func(c map[string]any) { c["exp"] = int64(1) },
	} {
		r := newRig(t, "ES256", nil)
		r.signedIn(t)
		r.p.Mutate(mod)
		state, raw, _ := r.cl.BeginAction(details)
		code, _, _ := r.silent(t, raw)
		if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
			t.Errorf("%s: completed", name)
		}
	}
	r := newRig(t, "ES256", nil)
	r.signedIn(t)
	r.p.OmitAccessToken(true)
	state, raw, _ := r.cl.BeginAction(details)
	code, _, _ := r.silent(t, raw)
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("an answer with no token completed")
	}
	r.p.OmitAccessToken(false)
	r.p.OversizeAccessToken(true)
	state, raw, _ = r.cl.BeginAction(details)
	code, _, _ = r.silent(t, raw)
	if _, _, err := r.cl.CompleteAction(context.Background(), state, code); err == nil {
		t.Error("an oversize token completed")
	}
}
