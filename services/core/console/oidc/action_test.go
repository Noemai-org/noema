package oidc_test

// UI-08 slice 2 (REQ-SEC-001, INV-12, INV-16; A2021, A2022, A1905): a sign-in for ONE exact action. The nonce the console sends is the action's hash, a raise or a release asks for a fresh login
// (prompt=login, max_age=0) and any other action asks for none (prompt=none), the provider's signed auth_time is all the console reads of freshness, and the code is spent by its first use.
// The token check is the same one fixed-algorithm check as the sign-in's, and it takes the tenant of the route, so the ops process, which serves several tenants, can use it. SYNTHETIC provider.

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
)

const actionNonce = "sha256:c7558e4002a35e843fed78160c2fd19521abc9f053b0dfdb484f4f9a9db14938"

func (r *rig) beginAction(t *testing.T, nonce string, fresh bool) (string, *url.URL) {
	t.Helper()
	id, raw, err := r.cl.BeginAction(nonce, fresh)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id, u
}

// browseQuiet plays the browser for `prompt=none`: the provider answers from the login it holds, with a redirect and no page.
func (r *rig) browseQuiet(t *testing.T, authURL string) (code, state string) {
	t.Helper()
	c := r.p.HTTPClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("no redirect: %d %v", resp.StatusCode, err)
	}
	return loc.Query().Get("code"), loc.Query().Get("state")
}

func TestAQuietActionSignInWithNoLoginHeldIsRefusedByTheProvider(t *testing.T) { // prompt=none: login_required, never a guess
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	_, u := r.beginAction(t, actionNonce, false)
	c := r.p.HTTPClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Get(u.String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if loc.Query().Get("error") != "login_required" || loc.Query().Get("code") != "" {
		t.Fatalf("the provider answered %s", resp.Header.Get("Location"))
	}
}

func TestAProviderThatDoesNotReauthenticateGivesNoFreshLogin(t *testing.T) { // A2021: the request for a fresh login is trusted for nothing; the signed time decides
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	r.p.IgnoreFreshLogin(true)
	id, u := r.beginAction(t, actionNonce, true)
	code, state := r.browse(t, u.String(), "alice")
	got, err := r.cl.CompleteAction(context.Background(), id, state, code)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Identity.AuthTime.Equal(r.clk.Now().Add(-20 * time.Second)) {
		t.Fatalf("the signed login time must be the old one, not what was asked for: %v", got.Identity.AuthTime)
	}
}

func TestAnActionSignInSendsTheActionsHashAsTheNonceAndAsksForWhatTheActionNeeds(t *testing.T) { // A2021, A1905
	r := newRig(t, "ES256", nil)
	_, fresh := r.beginAction(t, actionNonce, true)
	q := fresh.Query()
	if q.Get("nonce") != actionNonce || q.Get("prompt") != "login" || q.Get("max_age") != "0" || q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" {
		t.Fatalf("a fresh action's request: %v", q)
	}
	_, quiet := r.beginAction(t, actionNonce, false)
	q = quiet.Query()
	if q.Get("nonce") != actionNonce || q.Get("prompt") != "none" || q.Has("max_age") {
		t.Fatalf("a quiet action's request: %v", q)
	}
	for _, bad := range []string{"", "n", strings.Repeat("a", 200), "sha256:xyz", "line\nbreak"} {
		if _, _, err := r.cl.BeginAction(bad, true); err == nil {
			t.Errorf("nonce %q accepted", bad)
		}
	}
}

func TestACompletedActionSignInGivesTheTokenToForwardAndTheSignedLoginTime(t *testing.T) { // A2021: "fresh sign-in trusts ONLY the signed login time"
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice) // AuthAgo 20 s: the login the provider holds for her is 20 s old
	id, u := r.beginAction(t, actionNonce, true)
	code, state := r.browse(t, u.String(), "alice")
	got, err := r.cl.CompleteAction(context.Background(), id, state, code)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token == "" || got.Identity.Subject != "usr_alice1" || !got.Identity.AuthTime.Equal(r.clk.Now()) {
		t.Fatalf("a fresh login must carry auth_time = now: %+v", got.Identity)
	}
	// the same pick without the prompt is the person's old login: the provider holds it, so it keeps its own login time
	id, u = r.beginAction(t, actionNonce, false)
	code, state = r.browseQuiet(t, u.String())
	got, err = r.cl.CompleteAction(context.Background(), id, state, code)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Identity.AuthTime.Equal(r.clk.Now().Add(-20 * time.Second)) {
		t.Fatalf("a quiet action's login time is the provider's signed one: %v", got.Identity.AuthTime)
	}
}

func TestAnActionSignInIsSpentByItsFirstUseAndRefusesAnotherNonce(t *testing.T) { // INV-16, replay
	r := newRig(t, "ES256", nil)
	r.p.AddPerson("alice", alice)
	id, u := r.beginAction(t, actionNonce, true)
	code, state := r.browse(t, u.String(), "alice")
	if _, err := r.cl.CompleteAction(context.Background(), id, "wrong-state-wrong-state-wrong", code); err == nil {
		t.Fatal("a wrong state completed the action sign-in")
	}
	if _, err := r.cl.CompleteAction(context.Background(), id, state, code); err == nil {
		t.Fatal("a spent action sign-in completed (the first use spends it, right or wrong)")
	}
	// the provider signs a token whose nonce is not the one the console sent
	r.p.Mutate(func(c map[string]any) { c["nonce"] = "sha256:" + strings.Repeat("0", 64) })
	id, u = r.beginAction(t, actionNonce, true)
	code, state = r.browse(t, u.String(), "alice")
	if _, err := r.cl.CompleteAction(context.Background(), id, state, code); err == nil || oidc.Reason(err) != oidc.ReasonNonce {
		t.Fatalf("another nonce: %v", err)
	}
}

func newVerifier(t *testing.T, r *rig) *oidc.Verifier {
	t.Helper()
	v, err := oidc.NewVerifier(oidc.VerifierConfig{Issuer: r.p.Issuer(), ClientID: r.p.ClientID, Alg: r.p.Alg, GroupsClaim: "groups", Keys: r.p.KeysJSON(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, Clock: r.clk})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheVerifierTakesTheTenantOfTheCallAndTheAuthenticationMethods(t *testing.T) { // the ops process serves many tenants (A2028 is the console's, not ops')
	r := newRig(t, "ES256", nil)
	v := newVerifier(t, r)
	person := idptest.Person{Subject: "usr_alice1", Groups: []string{"noema-ops"}, Tenant: tenant, AuthAgo: 10 * time.Second, AMR: []string{"pwd", "hwk"}}
	claims := r.p.Claims(person, actionNonce)
	id, err := v.Verify(r.p.Sign(claims), actionNonce, tenant)
	if err != nil || id.Subject != "usr_alice1" || len(id.AMR) != 2 || id.AMR[1] != "hwk" || !id.AuthTime.Equal(r.clk.Now().Add(-10*time.Second)) {
		t.Fatalf("%+v %v", id, err)
	}
	if _, err := v.Verify(r.p.Sign(claims), actionNonce, "ten_other9"); err == nil || oidc.Reason(err) != oidc.ReasonTenant {
		t.Fatalf("another tenant's route accepted the token: %v", err)
	}
	if _, err := v.Verify(r.p.Sign(claims), "sha256:"+strings.Repeat("1", 64), tenant); err == nil || oidc.Reason(err) != oidc.ReasonNonce {
		t.Fatalf("another action's nonce accepted: %v", err)
	}
	claims["amr"] = "pwd" // a string where a list is: refused, never read as one factor
	if _, err := v.Verify(r.p.Sign(claims), actionNonce, tenant); err == nil {
		t.Fatal("amr as a string accepted")
	}
	other := map[string]string{"ES256": "RS256"}
	_ = other
	if _, err := oidc.NewVerifier(oidc.VerifierConfig{Issuer: r.p.Issuer(), ClientID: r.p.ClientID, Alg: "HS256", GroupsClaim: "groups", Keys: r.p.KeysJSON(), MaxLifetime: time.Minute, Clock: r.clk}); err == nil {
		t.Fatal("a MAC algorithm was accepted for a provider")
	}
}

func TestAnActionSignInReturnsToItsOwnAddressWhenOneIsConfigured(t *testing.T) { // an action's callback is not the login's: the cookie of each is its own
	r := newRig(t, "ES256", func(c *oidc.Config) {
		c.ActionRedirectURI = "https://console.example.invalid/console/v1/actions/callback"
	})
	r.p.AddPerson("alice", alice)
	_, lu := r.begin(t)
	if lu.Query().Get("redirect_uri") != "https://console.example.invalid/console/v1/login/callback" {
		t.Fatalf("a login returned to %s", lu.Query().Get("redirect_uri"))
	}
	id, au := r.beginAction(t, actionNonce, true)
	if au.Query().Get("redirect_uri") != "https://console.example.invalid/console/v1/actions/callback" {
		t.Fatalf("an action returned to %s", au.Query().Get("redirect_uri"))
	}
	code, state := r.browse(t, au.String(), "alice")
	if _, err := r.cl.CompleteAction(context.Background(), id, state, code); err != nil {
		t.Fatalf("the token exchange must name the address the action was begun with: %v", err)
	}
}

// A2138.4: a provider may issue either spelling of an ES256 signature. The console's check accepts both; nothing here keys on signature bytes. (The agent proposal signatures stay strict low-S in
// their own verifier; trust/operator's verifier is not touched by this slice. Listed for SR.)
func TestATokenInEitherSignatureSpellingIsAcceptedAndIsTheSameToken(t *testing.T) {
	r := newRig(t, "ES256", nil)
	v := newVerifier(t, r)
	claims := r.p.Claims(idptest.Person{Subject: "usr_alice1", Groups: []string{"noema-ops"}, Tenant: tenant, AuthAgo: 5 * time.Second}, actionNonce)
	low := r.p.Sign(claims)
	high := r.p.HighS(low)
	if low == high {
		t.Fatal("the two spellings are the same bytes")
	}
	a, errA := v.Verify(low, actionNonce, tenant)
	b, errB := v.Verify(high, actionNonce, tenant)
	if errA != nil || errB != nil {
		t.Fatalf("low-S %v, high-S %v", errA, errB)
	}
	if a.Subject != b.Subject || !a.AuthTime.Equal(b.AuthTime) {
		t.Fatal("the two spellings read as different identities")
	}
}
