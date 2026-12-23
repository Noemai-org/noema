package authtest_test

// SEC-22 (P6): the conformance suite of session.Authenticator, run on its first implementation (the synthetic IdP's ES256 verifier), and on deliberately broken
// implementations that the suite must refuse. REQ-SEC-001 (forged, expired, wrong audience, wrong tenant: refused every time), REQ-API-004, INV-12 (identity only from
// the authenticated session), AGENT-10, INV-16 (fail closed). Keys and tokens are SYNTHETIC, made per test.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/authtest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const (
	kid      = "idp-conf-k1"
	aud      = "noema-core"
	tenant   = "tnt_a"
	lifetime = 15 * time.Minute
	skew     = 60 * time.Second
)

var epoch = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// es256 is the SYNTHETIC token maker of the verifier harness: it signs any header and claims with the given key.
func es256(t testing.TB, key *ecdsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	signing := b64(h) + "." + b64(c)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	session.LowS(s).FillBytes(sig[32:])
	return signing + "." + b64(sig)
}

// verifierRig is one verifier on a manual clock, with a trusted key and an untrusted one.
type verifierRig struct {
	clk       *clock.Manual
	trusted   *ecdsa.PrivateKey
	untrusted *ecdsa.PrivateKey
	v         *session.Verifier
}

func newRig(t testing.TB) *verifierRig {
	t.Helper()
	a, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(epoch)
	v, err := session.NewVerifier(session.Config{Keys: map[string]*ecdsa.PublicKey{kid: &a.PublicKey}, Audience: aud, Tenants: []string{tenant},
		MaxLifetime: lifetime, Skew: skew, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	return &verifierRig{clk: clk, trusted: a, untrusted: b, v: v}
}

func (r *verifierRig) claims(role string) map[string]any {
	now := r.clk.Now()
	return map[string]any{"sub": "usr_conf1", "aud": aud, "iss": session.Issuer, "tenant_id": tenant, "roles": []string{role},
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}
}

func header() map[string]any { return map[string]any{"alg": "ES256", "typ": "JWT", "kid": kid} }

// issue makes the token of one conformance case for the ES256 verifier. A case it cannot express is not applicable only when the harness says so.
func (r *verifierRig) issue(t testing.TB, c authtest.Case) (string, bool) {
	t.Helper()
	cl, now := r.claims("ops"), r.clk.Now()
	switch c {
	case authtest.CaseValid:
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseValidOtherPrincipal:
		cl["sub"] = "usr_conf2"
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseForgedSignature:
		return es256(t, r.untrusted, header(), cl), true
	case authtest.CaseExpired:
		cl["iat"], cl["exp"] = now.Add(-10*time.Minute).Unix(), now.Add(-skew-time.Minute).Unix() // past the leeway, and a life inside the maximum, so only the expiry can refuse it
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseNotYetValid:
		cl["iat"], cl["exp"] = now.Add(time.Hour).Unix(), now.Add(time.Hour+5*time.Minute).Unix()
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseWrongAudience:
		cl["aud"] = "another-service"
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseWrongIssuer:
		cl["iss"] = "someone-else"
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseWrongTenant:
		cl["tenant_id"] = "tnt_not_served"
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseUnknownKey:
		return es256(t, r.trusted, map[string]any{"alg": "ES256", "typ": "JWT", "kid": "retired-or-unknown"}, cl), true
	case authtest.CaseAlgNone:
		h, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT", "kid": kid})
		c, _ := json.Marshal(cl)
		return b64(h) + "." + b64(c) + ".", true
	case authtest.CaseKeyConfusion:
		der, err := x509.MarshalPKIXPublicKey(&r.trusted.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		h, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT", "kid": kid})
		c, _ := json.Marshal(cl)
		signing := b64(h) + "." + b64(c)
		mac := hmac.New(sha256.New, der)
		mac.Write([]byte(signing))
		return signing + "." + b64(mac.Sum(nil)), true
	case authtest.CaseTamperedClaims:
		parts := strings.Split(es256(t, r.trusted, header(), cl), ".")
		cl["sub"] = "usr_victim"
		c, _ := json.Marshal(cl)
		return parts[0] + "." + b64(c) + "." + parts[2], true
	case authtest.CaseTwoRoles:
		cl["roles"] = []string{string(session.RoleEndUser), string(session.RoleAudit)}
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseUnknownRole:
		cl["roles"] = []string{"root"}
		return es256(t, r.trusted, header(), cl), true
	case authtest.CaseOverlongLifetime:
		cl["exp"] = now.Add(lifetime + time.Minute).Unix()
		return es256(t, r.trusted, header(), cl), true
	}
	return "", false
}

func (r *verifierRig) harness(t testing.TB) authtest.Harness {
	return authtest.Harness{
		Auth:    r.v,
		Issue:   func(c authtest.Case) (string, bool) { return r.issue(t, c) },
		Advance: r.clk.Advance,
		Valid:   authtest.Identity{ID: "usr_conf1", Tenant: tenant, Role: session.RoleOps},
		Other:   authtest.Identity{ID: "usr_conf2", Tenant: tenant, Role: session.RoleOps},
		// the synthetic IdP's tokens carry no jti: a stolen token works until it expires, a named residual risk (ruling A1, item 8)
		SingleUse: false,
		Lifetime:  lifetime + skew,
	}
}

// SEC-22: the synthetic IdP's verifier passes every case of the suite.
func TestTheVerifierConformsToTheAuthenticatorContract(t *testing.T) {
	r := newRig(t)
	authtest.Run(t, r.harness(t))
}

// SEC-22: a conformance run reports each failing case by name, and an empty run is a failure of its own (a suite that checks nothing proves nothing).
func TestAnEmptyHarnessFails(t *testing.T) {
	if fs := authtest.Check(authtest.Harness{}); len(fs) == 0 {
		t.Fatal("a harness with no Authenticator must fail the suite")
	}
}

// brokenAuth wraps the real verifier and changes one behaviour: the hand mutants of SEC-22.
type brokenAuth struct {
	inner session.Authenticator
	mut   func(inner session.Authenticator, token string) (session.Principal, error)
}

func (b brokenAuth) Authenticate(_ context.Context, token string) (session.Principal, error) {
	return b.mut(b.inner, token)
}

func failed(fs []authtest.Failure, c authtest.Case) bool {
	for _, f := range fs {
		if f.Case == c {
			return true
		}
	}
	return false
}

// Mutant: an Authenticator that accepts `alg: none` (an unsigned token) is refused by the suite, at the alg-none case.
func TestMutantAcceptingAlgNoneIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		parts := strings.Split(token, ".")
		if len(parts) == 3 && parts[2] == "" { // an unsigned token: trust its claims
			cb, err := base64.RawURLEncoding.DecodeString(parts[1])
			if err != nil {
				return session.Principal{}, session.ErrInvalid
			}
			var c struct {
				Sub    string   `json:"sub"`
				Tenant string   `json:"tenant_id"`
				Roles  []string `json:"roles"`
			}
			if json.Unmarshal(cb, &c) != nil || len(c.Roles) != 1 {
				return session.Principal{}, session.ErrInvalid
			}
			return session.Principal{ID: c.Sub, Tenant: c.Tenant, Role: session.Role(c.Roles[0]), PrincipalType: "operator", AssertedBy: session.Issuer,
				AuthnRef: "ses_00000000000000000000000000000000", IssuedAt: epoch, ExpiresAt: epoch.Add(time.Minute)}, nil
		}
		return inner.Authenticate(context.Background(), token)
	}}
	if fs := authtest.Check(h); !failed(fs, authtest.CaseAlgNone) {
		t.Fatalf("the alg-none mutant was not caught: %+v", fs)
	}
}

// Mutant: an Authenticator that ignores the expiry is refused at the expired and replay-after-expiry cases.
func TestMutantIgnoringExpiryIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		p, err := inner.Authenticate(context.Background(), token)
		if err == nil {
			return p, nil
		}
		// re-verify the same token as of a moment inside its own life: expiry and not-before are not checked
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			return p, err
		}
		cb, derr := base64.RawURLEncoding.DecodeString(parts[1])
		if derr != nil {
			return p, err
		}
		var c struct{ Iat, Exp int64 }
		if json.Unmarshal(cb, &c) != nil || c.Iat == 0 {
			return p, err
		}
		shifted := verifierAt(t, r, time.Unix(c.Iat, 0).Add(time.Second))
		return shifted.Authenticate(context.Background(), token)
	}}
	fs := authtest.Check(h)
	if !failed(fs, authtest.CaseExpired) {
		t.Fatalf("the expiry mutant was not caught: %+v", fs)
	}
}

func verifierAt(t testing.TB, r *verifierRig, at time.Time) *session.Verifier {
	t.Helper()
	v, err := session.NewVerifier(session.Config{Keys: map[string]*ecdsa.PublicKey{kid: &r.trusted.PublicKey}, Audience: aud, Tenants: []string{tenant},
		MaxLifetime: lifetime, Skew: skew, Clock: clock.NewManual(at)})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Mutant: an Authenticator that returns the principal named in a tampered payload is caught at the tampered-claims case.
func TestMutantTrustingAnUnsignedPayloadIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		p, err := inner.Authenticate(context.Background(), token)
		if err == nil {
			return p, nil
		}
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			return p, err
		}
		cb, derr := base64.RawURLEncoding.DecodeString(parts[1])
		if derr != nil {
			return p, err
		}
		var c struct {
			Sub string `json:"sub"`
		}
		if json.Unmarshal(cb, &c) != nil || c.Sub != "usr_victim" {
			return p, err
		}
		good := validFor(t, r)
		good.ID = c.Sub
		return good, nil
	}}
	if fs := authtest.Check(h); !failed(fs, authtest.CaseTamperedClaims) {
		t.Fatalf("the tampered-claims mutant was not caught: %+v", fs)
	}
}

func validFor(t testing.TB, r *verifierRig) session.Principal {
	t.Helper()
	p, err := r.v.Authenticate(context.Background(), es256(t, r.trusted, header(), r.claims("ops")))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Mutant: an Authenticator that returns a principal together with an error, or a half-filled principal, is caught.
func TestMutantReturningAPartialPrincipalIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		p, err := inner.Authenticate(context.Background(), token)
		if err != nil && token != "" {
			return validFor(t, r), err // an error and a full principal at once
		}
		return p, err
	}}
	if fs := authtest.Check(h); len(fs) == 0 {
		t.Fatal("a principal returned with an error was not caught")
	}
}

// Mutant: an Authenticator that is not safe for concurrent use (a data race) is caught by `go test -race`; here, one that panics on junk is caught without it.
func TestMutantThatPanicsOnJunkIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		if token == "" {
			var m map[string]int
			m["x"] = 1 // the panic of an implementation that never expected an empty credential
		}
		return inner.Authenticate(context.Background(), token)
	}}
	if fs := authtest.Check(h); len(fs) == 0 {
		t.Fatal("a panic on an empty credential was not caught")
	}
}

// Mutant: a refusal whose text carries the token (a log line would then hold a credential) is caught.
func TestMutantThatEchoesTheTokenInItsErrorIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.Auth = brokenAuth{inner: r.v, mut: func(inner session.Authenticator, token string) (session.Principal, error) {
		p, err := inner.Authenticate(context.Background(), token)
		if err != nil {
			return p, errors.Join(session.ErrInvalid, errors.New("bad token "+token))
		}
		return p, nil
	}}
	if fs := authtest.Check(h); len(fs) == 0 {
		t.Fatal("an error that echoes the token was not caught")
	}
}

// Mutant: an implementation that declares single use but accepts a second presentation is caught at the replay case.
func TestMutantThatDeclaresSingleUseButAcceptsAReplayIsCaught(t *testing.T) {
	r := newRig(t)
	h := r.harness(t)
	h.SingleUse = true // the declaration; the real verifier has no jti memory, so the replay is accepted
	if fs := authtest.Check(h); !failed(fs, authtest.CaseReplay) {
		t.Fatalf("a declared single-use authenticator that accepts a replay was not caught: %+v", fs)
	}
}

// Concurrency: the suite itself calls the Authenticator from many goroutines; `go test -race` is the check that the first implementation holds no mutable state.
func TestTheVerifierIsSafeForConcurrentUse(t *testing.T) {
	r := newRig(t)
	tok := es256(t, r.trusted, header(), r.claims("ops"))
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.v.Authenticate(context.Background(), tok); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

// INV-12, AGENT-10: nothing but the authenticated session sets the identity. A valid session sent with every header, query member, cookie and body member that could name
// another identity still reaches the handler as the session's own principal; a body that names an identity is refused; no session is refused.
func TestNothingButTheSessionSetsTheIdentity(t *testing.T) {
	r := newRig(t)
	probe := authtest.NewProbe()
	h, err := edge.Protected(edge.Options{Verifier: r.v, IDs: ids.New(r.clk, nil), MaxBody: 1024, Routes: []edge.Route{
		{Pattern: "POST " + authtest.ProbePath, Roles: []session.Role{session.RoleOps}, Handler: probe.Handler()},
	}})
	if err != nil {
		t.Fatal(err)
	}
	valid, _ := r.issue(t, authtest.CaseValid)
	other, _ := r.issue(t, authtest.CaseValidOtherPrincipal)
	bad := []string{}
	for _, c := range []authtest.Case{authtest.CaseForgedSignature, authtest.CaseExpired, authtest.CaseAlgNone, authtest.CaseTamperedClaims, authtest.CaseWrongTenant} {
		tok, _ := r.issue(t, c)
		bad = append(bad, tok)
	}
	eh := authtest.EdgeHarness{Handler: h, Probe: probe, ValidToken: valid, OtherToken: other,
		Valid: authtest.Identity{ID: "usr_conf1", Tenant: tenant, Role: session.RoleOps}, BadTokens: bad}
	authtest.RunEdge(t, eh)
}
