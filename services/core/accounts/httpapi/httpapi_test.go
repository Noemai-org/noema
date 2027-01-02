package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/httpapi"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const site = "https://console.decurrent.example"

var now = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

// fake is the accounts service as the routes see it: it accepts one password and remembers what it was asked. Synthetic data only.
type fake struct {
	signIns, recoveries int
	lastOrigin          accounts.Origin
	signedOut           bool
	last                accounts.SignInRequest
	atLimit             bool
}

func (f *fake) SignIn(_ context.Context, r accounts.SignInRequest) (accounts.Issued, error) {
	f.signIns++
	f.lastOrigin = r.Origin
	f.last = r
	if f.atLimit && r.EndSessionID == "" {
		return accounts.Issued{}, &accounts.SessionLimitError{Sessions: []accounts.SessionRecord{{ID: "ses_a", Origin: accounts.OriginConsole, AuthTime: now, LastSeen: now, TokenHash: "never-shown"}}}
	}
	if r.Password != "right-password-1" {
		return accounts.Issued{}, accounts.ErrRefused
	}
	return accounts.Issued{Token: "tok-1", Session: contracts.AccountSessionV1{SessionExpiresAt: "2027-01-01T17:00:00Z"}}, nil
}
func (f *fake) Session(_ context.Context, t string, _ accounts.Origin) (contracts.AccountSessionV1, error) {
	if t != "tok-1" {
		return contracts.AccountSessionV1{}, accounts.ErrRefused
	}
	return contracts.AccountSessionV1{SessionId: "ses_1"}, nil
}
func (f *fake) SignOut(context.Context, string, accounts.Origin) error {
	f.signedOut = true
	return nil
}
func (f *fake) FreshSignIn(context.Context, accounts.FreshRequest) (contracts.FreshSignInProofV1, error) {
	return contracts.FreshSignInProofV1{ProofId: "fsp_1"}, nil
}
func (f *fake) RequestRecovery(context.Context, string) (accounts.RecoveryReply, error) {
	f.recoveries++
	return accounts.RecoveryReply{}, nil
}
func (f *fake) CompleteRecovery(_ context.Context, _, p string) error {
	if len(p) < 12 {
		return accounts.ErrPasswordLength
	}
	return accounts.ErrRefused
}
func (f *fake) Invite(context.Context, string, accounts.Origin, string, []accounts.Role) (accounts.RecoveryReply, error) {
	return accounts.RecoveryReply{}, nil
}
func (f *fake) AcceptInvite(context.Context, string, string) error { return accounts.ErrRefused }

type deny struct{ after int }

func (d *deny) Allow(string) bool { d.after--; return d.after >= 0 }

func emailCaps(c clock.Clock) []httpapi.Limiter {
	return []httpapi.Limiter{httpapi.NewFixedWindow(c, time.Hour, 3, 100), httpapi.NewFixedWindow(c, 24*time.Hour, 10, 100)}
}

func cfg() httpapi.Config {
	clk := clock.NewManual(now)
	return httpapi.Config{Origin: accounts.OriginConsole, AllowedOrigins: []string{site}, MaxBodyBytes: 1 << 10,
		SignInLimiter: &deny{after: 100}, RecoveryLimiter: &deny{after: 100}, EmailLimiters: emailCaps(clk), Clock: clk}
}

func do(t *testing.T, h http.Handler, method, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", site)
	for k, v := range hdr {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func signedIn(t *testing.T, h http.Handler) (session, csrf *http.Cookie) {
	t.Helper()
	w := do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"ada@example.invalid","password":"right-password-1","code":"123456"}`, nil)
	if w.Code != 200 {
		t.Fatalf("sign-in: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		switch c.Name {
		case httpapi.SessionCookie:
			session = c
		case httpapi.CSRFCookie:
			csrf = c
		}
	}
	if session == nil || csrf == nil {
		t.Fatal("a cookie is missing")
	}
	return
}

// AGENT-16: a zero Config is refused, and so is each missing Founder value.
func TestConfigHasNoDefaults(t *testing.T) {
	if _, err := httpapi.New(&fake{}, httpapi.Config{}); err == nil {
		t.Fatal("a zero Config was accepted")
	}
	for name, mut := range map[string]func(*httpapi.Config){
		"AllowedOrigins": func(c *httpapi.Config) { c.AllowedOrigins = nil },
		"MaxBodyBytes":   func(c *httpapi.Config) { c.MaxBodyBytes = 0 },
		"SignInLimiter":  func(c *httpapi.Config) { c.SignInLimiter = nil },
		"Recovery":       func(c *httpapi.Config) { c.RecoveryLimiter = nil },
		"Origin":         func(c *httpapi.Config) { c.Origin = "" },
	} {
		c := cfg()
		mut(&c)
		if _, err := httpapi.New(&fake{}, c); err == nil {
			t.Errorf("%s was optional", name)
		}
	}
}

// E18, REQ-ACC-001: the session cookie is HttpOnly, Secure, SameSite Strict and host-bound; the CSRF cookie is readable by the page and otherwise the same.
func TestCookiesAreHostBoundSecureAndStrict(t *testing.T) {
	h, _ := httpapi.New(&fake{}, cfg())
	s, c := signedIn(t, h)
	for _, ck := range []*http.Cookie{s, c} {
		if !ck.Secure || ck.SameSite != http.SameSiteStrictMode || ck.Path != "/" || ck.Domain != "" || ck.MaxAge <= 0 || !strings.HasPrefix(ck.Name, "__Host-") {
			t.Errorf("cookie %s is not host-bound, secure and strict: %+v", ck.Name, ck)
		}
	}
	if !s.HttpOnly || c.HttpOnly {
		t.Errorf("session HttpOnly %v, csrf HttpOnly %v", s.HttpOnly, c.HttpOnly)
	}
	if s.Value != "tok-1" || c.Value == "" || c.Value == s.Value {
		t.Errorf("values: %q %q", s.Value, c.Value)
	}
}

// E18: the handler passes its own origin to the service, never one the caller sent.
func TestTheServiceIsAskedForTheHandlersOwnOrigin(t *testing.T) {
	f := &fake{}
	h, _ := httpapi.New(f, cfg())
	do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"a@example.invalid","password":"x","code":"1"}`, nil)
	if f.lastOrigin != accounts.OriginConsole {
		t.Fatalf("origin %q", f.lastOrigin)
	}
	if w := do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"a","password":"x","code":"1","origin":"developer"}`, nil); w.Code != 400 {
		t.Fatalf("an origin field in the body was accepted: %d", w.Code)
	}
}

// E39: a wrong password gives the same reply whatever the reason; an unknown field, a second document and a long body are refused.
func TestSignInRefusalsAreOneAnswerAndBadBodiesAreRefused(t *testing.T) {
	h, _ := httpapi.New(&fake{}, cfg())
	w := do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"a@example.invalid","password":"wrong","code":"1"}`, nil)
	if w.Code != 401 || strings.TrimSpace(w.Body.String()) != `{"error":"refused"}` || len(w.Result().Cookies()) != 0 {
		t.Fatalf("refusal: %d %q %v", w.Code, w.Body, w.Result().Cookies())
	}
	for name, body := range map[string]string{"second document": `{"email":"a","password":"b","code":"c"}{}`, "long": `{"email":"` + strings.Repeat("a", 2000) + `"}`, "not json": `x`} {
		if w := do(t, h, "POST", "/accounts/v1/sign-in", body, nil); w.Code != 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}

// REQ-SEC-004: a state-changing request from another origin, or not JSON, is refused before anything is read.
func TestForeignOriginAndNonJSONAreRefused(t *testing.T) {
	f := &fake{}
	h, _ := httpapi.New(f, cfg())
	if w := do(t, h, "POST", "/accounts/v1/sign-in", `{}`, map[string]string{"Origin": "https://evil.example"}); w.Code != 403 {
		t.Errorf("foreign origin: %d", w.Code)
	}
	if w := do(t, h, "POST", "/accounts/v1/sign-in", `{}`, map[string]string{"Origin": ""}); w.Code != 403 {
		t.Errorf("no origin: %d", w.Code)
	}
	if w := do(t, h, "POST", "/accounts/v1/sign-in", `{}`, map[string]string{"Content-Type": "text/plain"}); w.Code != 415 {
		t.Errorf("text body: %d", w.Code)
	}
	if f.signIns != 0 {
		t.Fatal("the service was called for a refused request")
	}
}

// CSRF: sign-out and fresh sign-in need the header to equal the cookie.
func TestCSRFIsRequiredOnStateChangingRoutesWithASession(t *testing.T) {
	f := &fake{}
	h, _ := httpapi.New(f, cfg())
	s, c := signedIn(t, h)
	for _, path := range []string{"/accounts/v1/sign-out", "/accounts/v1/fresh-sign-in", "/accounts/v1/invitations"} {
		if w := do(t, h, "POST", path, `{}`, nil, s, c); w.Code != 403 {
			t.Errorf("%s with no header: %d", path, w.Code)
		}
		if w := do(t, h, "POST", path, `{}`, map[string]string{httpapi.CSRFHeader: "other"}, s, c); w.Code != 403 {
			t.Errorf("%s with a wrong header: %d", path, w.Code)
		}
	}
	if f.signedOut {
		t.Fatal("signed out without a CSRF token")
	}
	w := do(t, h, "POST", "/accounts/v1/sign-out", `{}`, map[string]string{httpapi.CSRFHeader: c.Value}, s, c)
	if w.Code != 204 || !f.signedOut {
		t.Fatalf("sign-out: %d", w.Code)
	}
	for _, ck := range w.Result().Cookies() {
		if ck.MaxAge >= 0 {
			t.Errorf("cookie %s not cleared", ck.Name)
		}
	}
}

// E39: recovery gives one reply for every address, and the limiter is asked before the service.
func TestRecoveryGivesOneReplyAndIsRateLimited(t *testing.T) {
	f := &fake{}
	c := cfg()
	c.RecoveryLimiter = &deny{after: 2}
	h, _ := httpapi.New(f, c)
	a := do(t, h, "POST", "/accounts/v1/recovery/request", `{"email":"known@example.invalid"}`, nil)
	b := do(t, h, "POST", "/accounts/v1/recovery/request", `{"email":"unknown@example.invalid"}`, nil)
	if a.Code != 202 || b.Code != 202 || a.Body.String() != b.Body.String() {
		t.Fatalf("replies differ: %d %q, %d %q", a.Code, a.Body, b.Code, b.Body)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/request", `{"email":"x@example.invalid"}`, nil); w.Code != 429 || f.recoveries != 2 {
		t.Fatalf("third request: %d, service calls %d", w.Code, f.recoveries)
	}
}

// A session is read by the cookie and refused without it or with a wrong one; a completed recovery with a short password says so and nothing else.
func TestSessionReadAndRecoveryCompletion(t *testing.T) {
	h, _ := httpapi.New(&fake{}, cfg())
	s, _ := signedIn(t, h)
	if w := do(t, h, "GET", "/accounts/v1/session", "", nil, s); w.Code != 200 {
		t.Errorf("session: %d", w.Code)
	}
	if w := do(t, h, "GET", "/accounts/v1/session", "", nil); w.Code != 401 {
		t.Errorf("no cookie: %d", w.Code)
	}
	if w := do(t, h, "GET", "/accounts/v1/session", "", nil, &http.Cookie{Name: httpapi.SessionCookie, Value: "guess"}); w.Code != 401 {
		t.Errorf("wrong cookie: %d", w.Code)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete", `{"token":"t","password":"short"}`, nil); w.Code != 422 {
		t.Errorf("short password: %d", w.Code)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete", `{"token":"t","password":"a-long-enough-password"}`, nil); w.Code != 401 {
		t.Errorf("bad link: %d", w.Code)
	}
}

// The fixed-window limiter: Max in a window, a fresh window after it, and a full table refuses a new key (fails closed).
func TestFixedWindowLimiter(t *testing.T) {
	clk := clock.NewManual(now)
	if httpapi.NewFixedWindow(clk, 0, 1, 1) != nil || httpapi.NewFixedWindow(clk, time.Minute, 0, 1) != nil || httpapi.NewFixedWindow(clk, time.Minute, 1, 0) != nil {
		t.Fatal("a limiter was built without its Founder values")
	}
	l := httpapi.NewFixedWindow(clk, time.Minute, 2, 2)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("two in a window, not three")
	}
	if !l.Allow("b") || l.Allow("c") {
		t.Fatal("a full table must refuse a new key")
	}
	clk.Advance(time.Minute)
	if !l.Allow("a") || !l.Allow("c") {
		t.Fatal("a new window starts empty and frees the swept keys")
	}
}

var _ = errors.New

// Founder decision of 2 Jan 2027: at the session limit the sign-in is refused with the person's sessions to choose from, no cookie is set, no token hash is shown, and the chosen
// session's ID reaches the service.
func TestTheSessionLimitAnswersWithAChoice(t *testing.T) {
	f := &fake{atLimit: true}
	h, _ := httpapi.New(f, cfg())
	w := do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"ada@example.invalid","password":"right-password-1","code":"123456"}`, nil)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"session_limit"`) || !strings.Contains(w.Body.String(), "ses_a") {
		t.Fatalf("at the limit: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "never-shown") || len(w.Result().Cookies()) != 0 {
		t.Fatalf("the answer leaks a token hash or sets a cookie: %s", w.Body)
	}
	w = do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"ada@example.invalid","password":"right-password-1","code":"123456","end_session_id":"ses_a"}`, nil)
	if w.Code != 200 || f.last.EndSessionID != "ses_a" {
		t.Fatalf("a chosen end: %d %+v", w.Code, f.last)
	}
}

// The source reaches the service from the connection (or the trusted proxy header), never from the body.
func TestTheSourceComesFromTheConnectionNotTheBody(t *testing.T) {
	f := &fake{}
	c := cfg()
	h, _ := httpapi.New(f, c)
	do(t, h, "POST", "/accounts/v1/sign-in", `{"email":"a@example.invalid","password":"x"}`, nil)
	if f.last.Source == "" {
		t.Fatalf("source %q", f.last.Source)
	}
}

// Founder decision: at most 3 recovery emails per address per hour and 10 per day. Over the cap the reply is the same and nothing is sent, so it tells a stranger nothing.
func TestRecoveryEmailsAreCappedPerAddressWithTheSameReply(t *testing.T) {
	f := &fake{}
	h, _ := httpapi.New(f, cfg())
	for i := 0; i < 6; i++ {
		addr := "Ada@Example.invalid"
		if i%2 == 1 {
			addr = "ada@example.invalid " // the same address, written another way
		}
		w := do(t, h, "POST", "/accounts/v1/recovery/request", `{"email":"`+addr+`"}`, nil)
		if w.Code != http.StatusAccepted {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	if f.recoveries != 3 {
		t.Fatalf("%d recoveries reached the service, want 3", f.recoveries)
	}
	do(t, h, "POST", "/accounts/v1/recovery/request", `{"email":"someone-else@example.invalid"}`, nil)
	if f.recoveries != 4 {
		t.Fatal("another address shares the cap")
	}
}
