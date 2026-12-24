package session_test

// SEC-22 (P6, the identity seam): the session identity comes through one interface, session.Authenticator, and the synthetic IdP's ES256 verifier is its first
// implementation with no change of behaviour. REQ-SEC-001, REQ-API-004; INV-12 (identity only from the authenticated session), AGENT-10. A hostile or buggy
// Authenticator can only fail closed: whatever it returns is checked again before a request carries a principal. Keys and tokens are SYNTHETIC, made per test.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// REQ-SEC-001: the verifier of the synthetic IdP satisfies the interface and gives, through it, exactly what Verify gives.
func TestTheVerifierIsTheFirstAuthenticator(t *testing.T) {
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	var a session.Authenticator = v
	tok := mint(t, k.priv, goodHeader(), goodClaims(epoch))
	got, err := a.Authenticate(context.Background(), tok)
	if err != nil {
		t.Fatal(err)
	}
	want, err := v.Verify(tok)
	if err != nil || got != want {
		t.Fatalf("Authenticate %+v, Verify %+v (%v)", got, want, err)
	}
	if _, err := a.Authenticate(context.Background(), mint(t, k.other, goodHeader(), goodClaims(epoch))); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("a forged token must be ErrInvalid, got %v", err)
	}
}

// REQ-NFR-002, INV-16: a nil verifier behind the interface refuses; it never panics and never accepts.
func TestANilVerifierFailsClosed(t *testing.T) {
	var v *session.Verifier
	var a session.Authenticator = v
	p, err := a.Authenticate(context.Background(), "a.b.c")
	if !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
		t.Fatalf("%+v %v", p, err)
	}
}

// REQ-NFR-002, INV-12, INV-16 (A1794, mutant X4): a nil *Verifier called directly, with a token that a real verifier accepts, refuses with ErrInvalid and no principal. It must not reach
// Verify: the refusal is the nil check's own, whatever the credential is.
func TestANilVerifierRefusesAGoodCredentialAndNeverPanics(t *testing.T) {
	k := newKeys(t)
	good, _ := verifier(t, k, epoch)
	tok := mint(t, k.priv, goodHeader(), goodClaims(epoch))
	if _, err := good.Authenticate(context.Background(), tok); err != nil {
		t.Fatalf("the credential must be good for a real verifier: %v", err)
	}
	var none *session.Verifier
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a nil verifier panicked: %v", r)
		}
	}()
	for name, ctx := range map[string]context.Context{"live context": context.Background(), "nil context": nil} {
		p, err := none.Authenticate(ctx, tok)
		if !errors.Is(err, session.ErrInvalid) {
			t.Fatalf("%s: error %v, want ErrInvalid", name, err)
		}
		if p != (session.Principal{}) {
			t.Fatalf("%s: a nil verifier returned a principal %+v", name, p)
		}
	}
}

func validPrincipal() session.Principal {
	return session.Principal{ID: "usr_1", Tenant: "ten_a", Role: session.RoleOps, PrincipalType: "operator", AssertedBy: "idp.example.invalid",
		AuthnRef: "ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", IssuedAt: epoch, ExpiresAt: epoch.Add(5 * time.Minute)}
}

// INV-12: a principal is usable only when every field the rest of the core reads is set and consistent with the single role.
func TestValidatePrincipal(t *testing.T) {
	if err := session.ValidatePrincipal(validPrincipal()); err != nil {
		t.Fatalf("a complete principal was refused: %v", err)
	}
	for name, mut := range map[string]func(*session.Principal){
		"no id":                   func(p *session.Principal) { p.ID = "" },
		"no tenant":               func(p *session.Principal) { p.Tenant = "" },
		"no role":                 func(p *session.Principal) { p.Role = "" },
		"unknown role":            func(p *session.Principal) { p.Role = "admin" },
		"principal type of other": func(p *session.Principal) { p.PrincipalType = "end_user" },
		"no principal type":       func(p *session.Principal) { p.PrincipalType = "" },
		"no asserting issuer":     func(p *session.Principal) { p.AssertedBy = "" },
		"no session reference":    func(p *session.Principal) { p.AuthnRef = "" },
		"reference is the token":  func(p *session.Principal) { p.AuthnRef = "aaaaaaaaaa.bbbbbbbbbb.cccccccccc" },
		"short reference":         func(p *session.Principal) { p.AuthnRef = "ses_x" },
		"no issue time":           func(p *session.Principal) { p.IssuedAt = time.Time{} },
		"no expiry":               func(p *session.Principal) { p.ExpiresAt = time.Time{} },
		"expiry not after issue":  func(p *session.Principal) { p.ExpiresAt = p.IssuedAt },
		"subject too long":        func(p *session.Principal) { p.ID = strings.Repeat("x", session.MaxSubjectLen+1) },
	} {
		p := validPrincipal()
		mut(&p)
		if err := session.ValidatePrincipal(p); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

// fixedAuth is an Authenticator that returns what a test tells it to: the stand-in for an implementation that is wrong.
type fixedAuth struct {
	p   session.Principal
	err error
}

func (f fixedAuth) Authenticate(context.Context, string) (session.Principal, error) {
	return f.p, f.err
}

func through(t *testing.T, a session.Authenticator) (code int, calls int) {
	t.Helper()
	clk := clock.NewManual(epoch)
	h := session.Middleware(a, ids.New(clk, nil))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/investigations/x", nil)
	req.Header.Set("Authorization", "Bearer opaque-credential")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, calls
}

// INV-12, INV-16: the middleware takes any Authenticator and fails closed on a result it cannot trust: an error with a principal, a nil error with an empty or
// inconsistent principal. Only a complete principal with no error reaches the handler.
func TestTheMiddlewareDoesNotTrustAnAuthenticator(t *testing.T) {
	if code, calls := through(t, fixedAuth{p: validPrincipal()}); code != http.StatusNoContent || calls != 1 {
		t.Fatalf("a good result: %d, %d calls", code, calls)
	}
	for name, a := range map[string]fixedAuth{
		"error with a full principal": {p: validPrincipal(), err: errors.New("idp down")},
		"nil error, empty principal":  {},
		"nil error, no tenant":        {p: func() session.Principal { p := validPrincipal(); p.Tenant = ""; return p }()},
		"nil error, unknown role":     {p: func() session.Principal { p := validPrincipal(); p.Role = "root"; return p }()},
	} {
		if code, calls := through(t, a); code != http.StatusUnauthorized || calls != 0 {
			t.Errorf("%s: status %d, handler ran %d times", name, code, calls)
		}
	}
}

// INV-16: a request that has ended is not authenticated, and an Authenticator is handed the request's own context (so an adapter with I/O can honour its deadline).
func TestAnEndedRequestIsNotAuthenticatedAndTheContextIsTheRequests(t *testing.T) {
	k := newKeys(t)
	v, _ := verifier(t, k, epoch)
	tok := mint(t, k.priv, goodHeader(), goodClaims(epoch))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := v.Authenticate(ctx, tok); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("a cancelled request was authenticated: %v", err)
	}
	var seen context.Context
	probe := ctxAuth(func(c context.Context, _ string) (session.Principal, error) { seen = c; return validPrincipal(), nil })
	type ctxKey struct{}
	clk := clock.NewManual(epoch)
	h := session.Middleware(probe, ids.New(clk, nil))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	req := httptest.NewRequest(http.MethodGet, "/v1/investigations/x", nil).WithContext(context.WithValue(context.Background(), ctxKey{}, "request"))
	req.Header.Set("Authorization", "Bearer opaque")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen == nil || seen.Value(ctxKey{}) != "request" {
		t.Fatal("the Authenticator was not given the request's context")
	}
}

type ctxAuth func(context.Context, string) (session.Principal, error)

func (f ctxAuth) Authenticate(c context.Context, s string) (session.Principal, error) { return f(c, s) }
