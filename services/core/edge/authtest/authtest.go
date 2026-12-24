// Package authtest is the conformance suite of session.Authenticator, the seam through which the session identity reaches the core (SEC-22, P6; REQ-SEC-001, REQ-API-004;
// INV-12, AGENT-10, INV-16). Any implementation (the synthetic IdP's ES256 verifier today, an OIDC adapter before go-live, a SAML adapter later) passes Run before it is
// mounted. The suite holds no implementation of its own: the implementation's test supplies a Harness that can mint a token for each case, and the suite judges what the
// Authenticator does with it. It is a test helper: no production package imports it (AGENT-25: every key and token it is run with is SYNTHETIC).
//
// What a case is, and why it is here:
//
//	forged signature, tampered claims   the signature is the only proof of who the caller is (INV-12)
//	expired, not yet valid, replay      time is part of the proof; a token is not good forever
//	wrong audience, issuer, tenant      a token made for another service, another IdP or a tenant this deployment does not serve is another caller's token
//	alg none, key confusion             the two classic ways to make a verifier trust a token it cannot check
//	unknown key, two roles, unknown role, overlong lifetime   shapes that a verifier must refuse and never repair
//
// A refusal is one error: errors.Is(err, session.ErrInvalid), no principal, and no text of the token in the message. An accepted token gives a principal that
// session.ValidatePrincipal accepts and that names exactly the identity the token was made for.
package authtest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// Case names one thing the suite does to an Authenticator.
type Case string

// The cases a Harness can be asked to mint (Issue) and the checks that are not tokens (Check*), by name in a Failure.
const (
	CaseValid                Case = "valid"
	CaseValidOtherPrincipal  Case = "valid_other_principal"
	CaseForgedSignature      Case = "forged_signature"
	CaseExpired              Case = "expired"
	CaseNotYetValid          Case = "not_yet_valid"
	CaseWrongAudience        Case = "wrong_audience"
	CaseWrongIssuer          Case = "wrong_issuer"
	CaseWrongTenant          Case = "wrong_tenant"
	CaseTamperedClaims       Case = "tampered_claims"
	CaseAlgNone              Case = "alg_none"
	CaseKeyConfusion         Case = "key_confusion"
	CaseUnknownKey           Case = "unknown_key"
	CaseTwoRoles             Case = "two_roles"
	CaseUnknownRole          Case = "unknown_role"
	CaseOverlongLifetime     Case = "overlong_lifetime"
	CaseReplay               Case = "replay"
	CaseReplayAfterExpiry    Case = "replay_after_expiry"
	CaseJunk                 Case = "junk"
	CaseConcurrency          Case = "concurrency"
	CaseHarness              Case = "harness"
	CasePrincipalIsolation   Case = "principal_isolation"
	CaseEdgeIdentitySource   Case = "edge_identity_source"
	CaseEdgeUniformRefusal   Case = "edge_uniform_refusal"
	CaseEdgeNoSessionRefusal Case = "edge_no_session_refusal"
)

// mandatory are the cases every implementation must be able to express. The others depend on the token format (an opaque token has no `alg`), so a Harness may declare one
// not applicable, with a reason; a case that is neither expressed nor declared is a failure.
var mandatory = []Case{CaseValid, CaseValidOtherPrincipal, CaseForgedSignature, CaseExpired, CaseNotYetValid, CaseWrongAudience, CaseWrongIssuer, CaseWrongTenant, CaseTamperedClaims}

// formatSpecific may be declared not applicable.
var formatSpecific = []Case{CaseAlgNone, CaseKeyConfusion, CaseUnknownKey, CaseTwoRoles, CaseUnknownRole, CaseOverlongLifetime}

// Identity is who a valid token names. Compared field by field with the principal the Authenticator returns.
type Identity struct {
	ID     string
	Tenant string
	Role   session.Role
}

// Harness is what an implementation's test supplies.
type Harness struct {
	// Auth is the Authenticator under test, built with a clock the harness controls.
	Auth session.Authenticator
	// Issue returns a token of the case, made as of the clock's now, or false when the format cannot express it (then NotApplicable must say why). CaseValid names
	// Valid; CaseValidOtherPrincipal names Other; every other case is a token an Authenticator must refuse. Each call returns a fresh token (a single-use token has a new
	// identifier each time). It is called from one goroutine.
	Issue func(Case) (token string, ok bool)
	// Advance moves the Authenticator's clock forward. Required: the suite proves that a token stops being good.
	Advance func(time.Duration)
	// Valid and Other are the two principals CaseValid and CaseValidOtherPrincipal name.
	Valid, Other Identity
	// SingleUse declares that the implementation refuses a second presentation of the same token (an identifier it remembers). The synthetic IdP's tokens carry none: a stolen
	// token works until it expires, a named residual risk (ruling A1, item 8). A declaration is checked, not trusted: a single-use Authenticator that accepts a replay fails.
	SingleUse bool
	// Lifetime is the longest a token this harness issues can stay acceptable, leeway included; the suite advances the clock past it to prove expiry. Required, positive.
	Lifetime time.Duration
	// NotApplicable lists format-specific cases the token format cannot express, each with the reason. Only format-specific cases may be listed.
	NotApplicable map[Case]string
}

// Failure is one thing an Authenticator got wrong.
type Failure struct {
	Case Case
	Msg  string
}

func (f Failure) String() string { return fmt.Sprintf("%s: %s", f.Case, f.Msg) }

// Run runs Check and reports each failure on t.
func Run(t testing.TB, h Harness) {
	t.Helper()
	for _, f := range Check(h) {
		t.Errorf("authenticator conformance: %s", f)
	}
}

// outcome is what one call did, panic included: an Authenticator that panics on a credential has failed to refuse it.
type outcome struct {
	p        session.Principal
	err      error
	panicked any
}

func call(a session.Authenticator, token string) (o outcome) {
	defer func() {
		if r := recover(); r != nil {
			o.panicked = r
		}
	}()
	o.p, o.err = a.Authenticate(context.Background(), token)
	return o
}

// refused judges one call that must be a refusal. It returns the defect or "".
func refused(o outcome, token string) string {
	switch {
	case o.panicked != nil:
		return "the Authenticator panicked on the credential"
	case o.err == nil:
		return "the token was accepted"
	case !errors.Is(o.err, session.ErrInvalid):
		return "the refusal is not session.ErrInvalid: " + errClass(o.err)
	case o.p != (session.Principal{}):
		return "a principal was returned together with the refusal"
	case len(token) >= 8 && strings.Contains(o.err.Error(), token):
		return "the error text carries the token"
	}
	return ""
}

// errClass never repeats the error text (it may hold a credential): its type only.
func errClass(err error) string { return fmt.Sprintf("%T", err) }

// Check runs the whole suite and returns every failure. An empty list means the Authenticator conforms.
func Check(h Harness) []Failure {
	var fs []Failure
	add := func(c Case, format string, args ...any) {
		fs = append(fs, Failure{Case: c, Msg: fmt.Sprintf(format, args...)})
	}
	if h.Auth == nil || h.Issue == nil || h.Advance == nil || h.Lifetime <= 0 || h.Valid == (Identity{}) || h.Other == (Identity{}) || h.Valid == h.Other {
		return []Failure{{Case: CaseHarness, Msg: "the harness needs an Authenticator, Issue, Advance, a positive Lifetime and two different identities: a suite that checks nothing proves nothing"}}
	}
	for c, why := range h.NotApplicable {
		if why == "" || !contains(formatSpecific, c) {
			add(CaseHarness, "%s cannot be declared not applicable (only the format-specific cases, with a reason)", c)
		}
	}
	issue := func(c Case) (string, bool) {
		tok, ok := h.Issue(c)
		if !ok || tok == "" {
			if contains(mandatory, c) {
				add(CaseHarness, "the harness cannot express the mandatory case %s", c)
			} else if h.NotApplicable[c] == "" {
				add(CaseHarness, "the harness cannot express %s and does not declare it not applicable", c)
			}
			return "", false
		}
		return tok, true
	}

	// 1. A valid token gives exactly the identity it names, in a principal the rest of the core can use.
	validOK := func(id Identity, c Case) (session.Principal, bool) {
		tok, ok := issue(c)
		if !ok {
			return session.Principal{}, false
		}
		o := call(h.Auth, tok)
		if o.panicked != nil || o.err != nil {
			add(c, "a valid token was refused or panicked")
			return session.Principal{}, false
		}
		if err := session.ValidatePrincipal(o.p); err != nil {
			add(c, "the principal is not usable: %v", err)
		}
		if o.p.ID != id.ID || o.p.Tenant != id.Tenant || o.p.Role != id.Role {
			add(c, "the principal is not the one the token names")
		}
		return o.p, true
	}
	first, ok1 := validOK(h.Valid, CaseValid)
	other, ok2 := validOK(h.Other, CaseValidOtherPrincipal)
	if ok1 && ok2 && first.AuthnRef == other.AuthnRef {
		add(CasePrincipalIsolation, "two different principals share one session reference")
	}

	// 2. Every token that must be refused is refused, as one error that holds nothing of the token.
	for _, c := range append(append([]Case{}, mandatory[2:]...), formatSpecific...) {
		tok, ok := issue(c)
		if !ok {
			continue
		}
		if why := refused(call(h.Auth, tok), tok); why != "" {
			add(c, "%s", why)
		}
	}

	// 3. Junk is refused without a panic: empty, huge, binary, a valid token with anything added or taken away.
	junk := []string{"", " ", ".", "..", "...", "a.b.c", "Bearer", "\x00\x00\x00", "null", "{}", "[]", strings.Repeat("a", 1<<20), strings.Repeat(".", 1<<16), "a." + strings.Repeat("b", 1<<16) + ".c"}
	if tok, ok := issue(CaseValid); ok {
		junk = append(junk, " "+tok, tok+" ", tok+"\n", tok+".extra", "Bearer "+tok, tok[:len(tok)/2], strings.ToUpper(tok))
		if len(tok) > 1 {
			junk = append(junk, tok[:len(tok)-1])
		}
	}
	for _, j := range junk {
		if why := refused(call(h.Auth, j), j); why != "" {
			add(CaseJunk, "%s (credential of %d bytes)", why, len(j))
		}
	}

	// 4. State does not bleed between principals: A, B, A again give A, B, A.
	if ok1 && ok2 {
		again, ok := validOK(h.Valid, CaseValid)
		if ok && again.AuthnRef != first.AuthnRef {
			add(CasePrincipalIsolation, "the same principal got a different session reference after another principal was authenticated")
		}
	}

	// 5. Concurrent use: many goroutines, good and bad tokens at once, each answer judged on its own (run the tests with -race for the data-race half of this check).
	good, okG := issue(CaseValid)
	forged, okF := issue(CaseForgedSignature)
	if okG && okF {
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				og, of := call(h.Auth, good), call(h.Auth, forged)
				mu.Lock()
				defer mu.Unlock()
				// A single-use Authenticator refuses every presentation after the first, so only a panic or a wrong principal is a defect for it.
				if og.panicked != nil || (og.err == nil && og.p.ID != h.Valid.ID) || (og.err != nil && !h.SingleUse) {
					add(CaseConcurrency, "a valid token was mishandled under concurrent use")
				}
				if why := refused(of, forged); why != "" {
					add(CaseConcurrency, "under concurrent use: %s", why)
				}
			}()
		}
		wg.Wait()
	}

	// 6. Replay. Presenting the same token twice: a single-use Authenticator refuses the second, any other gives the same principal both times.
	if tok, ok := issue(CaseValid); ok {
		o1, o2 := call(h.Auth, tok), call(h.Auth, tok)
		switch {
		case o1.panicked != nil || o1.err != nil:
			add(CaseReplay, "the first presentation of a valid token was refused")
		case h.SingleUse:
			if why := refused(o2, tok); why != "" {
				add(CaseReplay, "declared single use, but the second presentation: %s", why)
			}
		case o2.err != nil || o2.p != o1.p:
			add(CaseReplay, "the same token gave a different answer the second time")
		}
	}

	// 7. A token stops being good: after the clock passes the longest life, the same token is refused (last, because it moves the clock).
	if tok, ok := issue(CaseValid); ok {
		if o := call(h.Auth, tok); o.err != nil || o.panicked != nil {
			add(CaseReplayAfterExpiry, "a fresh valid token was refused before the clock moved")
		}
		h.Advance(h.Lifetime + time.Second)
		if why := refused(call(h.Auth, tok), tok); why != "" {
			add(CaseReplayAfterExpiry, "after its lifetime: %s", why)
		}
	}
	return fs
}

func contains(list []Case, c Case) bool {
	for _, x := range list {
		if x == c {
			return true
		}
	}
	return false
}
