package oidcidp_test

// TRU-RELEASE-2b (A2029; REQ-SEC-001, REQ-API-004; INV-12, INV-16): what the adapter takes from a token and what it refuses, beyond the shared conformance suite: the principal's own fields, the claims an
// enterprise provider sends in other shapes, the header members that could name a key, the principal identifier the Record can carry, and a verifier that was never given keys. SYNTHETIC.

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

func (r *rig) authenticate(tok string) (session.Principal, error) {
	return r.a.Authenticate(context.Background(), tok)
}

func mustRefuse(t *testing.T, what string, p session.Principal, err error) {
	t.Helper()
	if err == nil || !errors.Is(err, session.ErrInvalid) || p != (session.Principal{}) {
		t.Errorf("%s: got %+v, %v; want one refusal that is session.ErrInvalid and no principal", what, p, err)
	}
}

// A valid token gives every field the core reads from the verified session, and nothing of the token.
func TestAValidTokenGivesTheVerifiedPrincipalAndNothingOfTheToken(t *testing.T) {
	r := newRig(t, options{})
	tok := r.p.Mint(r.token("usr-7f3a", tenantA, "grp-approvers"))
	p, err := r.authenticate(tok)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "usr-7f3a" || p.Tenant != tenantA || p.Role != session.RoleApprover || p.PrincipalType != "approver" || p.AssertedBy != r.p.Issuer {
		t.Errorf("%+v", p)
	}
	if !regexp.MustCompile(`^ses_[0-9a-f]{32}$`).MatchString(p.AuthnRef) || strings.Contains(p.AuthnRef, tok) {
		t.Errorf("the session reference %q", p.AuthnRef)
	}
	if !p.IssuedAt.Equal(r.clk.Now().Truncate(time.Second)) || !p.ExpiresAt.Equal(r.clk.Now().Add(maxLife).Truncate(time.Second)) {
		t.Errorf("times %v %v", p.IssuedAt, p.ExpiresAt)
	}
	if err := session.ValidatePrincipal(p); err != nil {
		t.Errorf("the core cannot use the principal: %v", err)
	}
}

// The principal's identifier is one the Record and the approval tables can carry (principalid), or the token is refused: an identifier the Record cannot hold is no principal.
func TestASubjectTheRecordCannotCarryIsRefused(t *testing.T) {
	r := newRig(t, options{})
	for _, sub := range []string{"", "a:b", "ann@example.invalid", "a b", "-leading", strings.Repeat("a", 65), "a\nb", "ü", "a|b", "a/b"} {
		p, err := r.authenticate(r.p.Mint(r.token(sub, tenantA, "grp-approvers")))
		mustRefuse(t, "subject "+sub, p, err)
	}
	if _, err := r.authenticate(r.p.Mint(r.token(strings.Repeat("a", 64), tenantA, "grp-approvers"))); err != nil {
		t.Errorf("a 64-character subject: %v", err)
	}
}

// aud: a string or a list that names the audience; anything else is another service's token.
func TestTheAudienceIsAStringOrAListThatNamesIt(t *testing.T) {
	r := newRig(t, options{})
	for name, aud := range map[string]any{"a list that names it": []string{"other", r.p.Audience}, "the string": r.p.Audience} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Audience = aud
		if _, err := r.authenticate(r.p.Mint(tok)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, aud := range map[string]any{"a list without it": []string{"other", "another"}, "an empty list": []string{}, "a number": 7, "a near miss": r.p.Audience + "x", "the case differs": strings.ToUpper(r.p.Audience), "an object": map[string]any{"a": 1}} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Audience = aud
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, name, p, err)
	}
}

// The issuer is compared for exact equality: a trailing slash or another case is another issuer.
func TestTheIssuerIsComparedExactly(t *testing.T) {
	r := newRig(t, options{})
	for _, iss := range []string{r.p.Issuer + "/", strings.ToUpper(r.p.Issuer), " " + r.p.Issuer, ""} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Issuer = iss
		if iss == "" { // a missing issuer: remove the claim
			tok.Issuer = r.p.Issuer
			tok.Extra = map[string]any{"iss": nil}
		}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, "issuer "+iss, p, err)
	}
}

// Numbers of time are whole seconds: a float, a string and a missing claim are refused, as are a lifetime that is not positive and a lifetime over the maximum.
func TestTimeClaimsAreWholeSecondsAndTheLifetimeIsBounded(t *testing.T) {
	r := newRig(t, options{})
	now := r.clk.Now().Unix()
	for name, extra := range map[string]map[string]any{
		"a float exp":      {"exp": float64(now) + 600.5},
		"a string exp":     {"exp": "9999999999"},
		"no exp":           {"exp": nil},
		"no iat":           {"iat": nil},
		"a string iat":     {"iat": "1"},
		"exp equals iat":   {"iat": now, "exp": now},
		"exp before iat":   {"iat": now, "exp": now - 1},
		"a negative iat":   {"iat": -1},
		"an enormous exp":  {"exp": int64(1) << 62},
		"a lifetime over":  {"exp": now + int64(maxLife/time.Second) + 1},
		"a null iat":       {"iat": nil},
		"an iat in future": {"iat": now + int64(skew/time.Second) + 5, "exp": now + 3600},
	} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Extra = extra
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, name, p, err)
	}
}

// The header may name only alg, kid and typ: a token that names its own key or carries critical extensions is refused whatever its signature, and the header's alg never chooses the check.
func TestAHeaderThatCouldNameOrChangeTheKeyIsRefused(t *testing.T) {
	r := newRig(t, options{})
	for _, member := range []string{"jwk", "jku", "x5u", "x5c", "crit", "zip", "x5t", "cty"} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Header = map[string]any{member: "x"}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, "header member "+member, p, err)
	}
	for _, alg := range []string{"RS256", "HS256", "ES384", "PS256", "none", "es256", ""} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Alg = alg
		if alg == "" {
			tok.Header = map[string]any{"alg": ""}
		}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, "alg "+alg, p, err)
	}
}

// A provider configured for RS256 refuses an ES256 token and the other way round: the configured algorithm chooses the check, never the token.
func TestTheConfiguredAlgorithmIsTheOnlyOne(t *testing.T) {
	rs := newRig(t, options{alg: "RS256"})
	es := newRig(t, options{alg: "ES256"})
	if _, err := rs.authenticate(es.p.Mint(es.token("usr-1", tenantA, "grp-approvers"))); err == nil {
		t.Error("an ES256 token was accepted by an RS256 adapter")
	}
	if _, err := es.authenticate(rs.p.Mint(rs.token("usr-1", tenantA, "grp-approvers"))); err == nil {
		t.Error("an RS256 token was accepted by an ES256 adapter")
	}
}

// Groups map to one role. None, two roles, a group that is not mapped and a groups claim of the wrong type are refused; two groups of the one role are one role.
func TestGroupsGiveExactlyOneRole(t *testing.T) {
	r := newRig(t, options{})
	for name, groups := range map[string][]string{"none": nil, "unmapped only": {"grp-x"}, "two roles": {"grp-approvers", "grp-ops"}} {
		tok := r.token("usr-1", tenantA, groups...)
		if groups == nil {
			tok.Extra = map[string]any{"groups": nil}
		}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, name, p, err)
	}
	tok := r.token("usr-1", tenantA, "grp-approvers", "grp-approvers")
	if p, err := r.authenticate(r.p.Mint(tok)); err != nil || p.Role != session.RoleApprover {
		t.Errorf("one role named twice: %+v %v", p, err)
	}
	// A2022: a group that is not in the map gets nothing and takes nothing away: an enterprise person belongs to many groups.
	tok = r.token("usr-1", tenantA, "grp-x", "grp-approvers", "grp-y")
	if p, err := r.authenticate(r.p.Mint(tok)); err != nil || p.Role != session.RoleApprover {
		t.Errorf("a mapped group among unmapped ones: %+v %v", p, err)
	}
	for name, extra := range map[string]any{"a string": "grp-approvers", "numbers": []int{1, 2}, "an object": map[string]any{"grp-approvers": true}} {
		tok := r.token("usr-1", tenantA)
		tok.Extra = map[string]any{"groups": extra}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, "groups as "+name, p, err)
	}
}

// The tenant is the token's and must be one the deployment serves; a token with none, a list of tenants or a non-string is refused, and the tenant is never taken from anywhere else.
func TestTheTenantIsTheTokensAndMustBeServed(t *testing.T) {
	r := newRig(t, options{tenants: []string{tenantA}})
	if _, err := r.authenticate(r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))); err != nil {
		t.Fatal(err)
	}
	for name, tenant := range map[string]any{"another tenant": tenantB, "none": nil, "a list": []string{tenantA}, "a number": 4, "empty": "", "with a space": tenantA + " "} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Extra = map[string]any{"tenant_id": tenant}
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, name, p, err)
	}
}

// A token the signature of which was never checked against a key is never accepted: an adapter that was given no keys refuses everything, and so does a nil one.
func TestAnAdapterWithNoKeysAndANilAdapterRefuseEverything(t *testing.T) {
	r := newRig(t, options{})
	empty, err := oidcNew(t, r)
	if err != nil {
		t.Fatal(err)
	}
	tok := r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))
	p, err := empty.Authenticate(context.Background(), tok)
	mustRefuse(t, "no keys loaded", p, err)
	var none *oidcAuthority
	p, err = none.Authenticate(context.Background(), tok)
	mustRefuse(t, "a nil adapter", p, err)
	if ok, err := none.InForce(context.Background(), tenantA, "usr-1"); ok || err == nil {
		t.Errorf("a nil adapter shows a person in force: %v %v", ok, err)
	}
}

// A cancelled request is refused before anything is read, and an unusable context is refused.
func TestACancelledRequestIsRefused(t *testing.T) {
	r := newRig(t, options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, err := r.a.Authenticate(ctx, r.p.Mint(r.token("usr-1", tenantA, "grp-approvers")))
	mustRefuse(t, "cancelled", p, err)
	p, err = r.a.Authenticate(nil, r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))) //nolint:staticcheck // a nil context is refused, never dereferenced
	mustRefuse(t, "nil context", p, err)
}

// Nothing of the token is in an error, a credential of any size is refused without a panic.
func TestNoRefusalHoldsTheToken(t *testing.T) {
	r := newRig(t, options{})
	tok := r.p.Forge(r.token("usr-1", tenantA, "grp-approvers"))
	_, err := r.authenticate(tok)
	if err == nil || strings.Contains(err.Error(), tok) || strings.Contains(err.Error(), tok[:20]) {
		t.Fatalf("%v", err)
	}
	for _, huge := range []string{strings.Repeat("a", 1<<20), strings.Repeat("a.", 1<<15), "a." + strings.Repeat("b", 1<<17) + ".c"} {
		p, err := r.authenticate(huge)
		mustRefuse(t, "a huge credential", p, err)
	}
}

// A clock that jumps back and forth: a token is judged at each instant on its own.
func TestAClockJumpIsJudgedAtEachInstant(t *testing.T) {
	r := newRig(t, options{})
	tok := r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))
	r.clk.Advance(maxLife + skew + time.Second)
	if p, err := r.authenticate(tok); err == nil {
		t.Fatalf("an expired token was accepted: %+v", p)
	}
	fresh := r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))
	if _, err := r.authenticate(fresh); err != nil {
		t.Errorf("a token issued now: %v", err)
	}
}

// A token that is not valid yet is refused (SR on #1797; RFC 7519 section 4.1.5). nbf is optional; when it is there it must be a whole number of seconds and not later than now plus the skew.
func TestATokenNotValidYetIsRefusedAndAnAbsentNbfIsNot(t *testing.T) {
	r := newRig(t, options{})
	now := r.clk.Now().Unix()
	for name, extra := range map[string]map[string]any{
		"an nbf in the future": {"nbf": now + int64(skew/time.Second) + 5},
		"a float nbf":          {"nbf": float64(now) + 0.5},
		"a string nbf":         {"nbf": "1"},
		"a negative nbf":       {"nbf": -1},
	} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Extra = extra
		p, err := r.authenticate(r.p.Mint(tok))
		mustRefuse(t, name, p, err)
	}
	for name, extra := range map[string]map[string]any{
		"no nbf":                 {},
		"an nbf now":             {"nbf": now},
		"an nbf inside the skew": {"nbf": now + int64(skew/time.Second) - 1},
	} {
		tok := r.token("usr-1", tenantA, "grp-approvers")
		tok.Extra = extra
		if _, err := r.authenticate(r.p.Mint(tok)); err != nil {
			t.Fatalf("%s: a token that is valid was refused: %v", name, err)
		}
	}
}
