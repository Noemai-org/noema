package oidcidp_test

// TRU-RELEASE-2b (A2029; SEC-22 P6: edge/authtest; REQ-SEC-001, REQ-API-004; INV-12, INV-16): the OIDC adapter passes the conformance suite every session.Authenticator passes before it is mounted, for the
// two algorithms an identity provider may be configured with (A2022: one fixed algorithm, ES256 or RS256, and no other). Keys and tokens are SYNTHETIC.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/authtest"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

func harness(r *rig) authtest.Harness {
	issue := func(c authtest.Case) (string, bool) {
		tok := r.token("usr-valid", tenantA, "grp-approvers")
		switch c {
		case authtest.CaseValid:
			return r.p.Mint(tok), true
		case authtest.CaseValidOtherPrincipal:
			return r.p.Mint(r.token("usr-other", tenantB, "grp-customers")), true
		case authtest.CaseForgedSignature:
			return r.p.Forge(tok), true
		case authtest.CaseExpired:
			tok.IssuedAt, tok.ExpiresAt = r.clk.Now().Add(-2*maxLife), r.clk.Now().Add(-maxLife-skew-1)
			return r.p.Mint(tok), true
		case authtest.CaseNotYetValid:
			tok.IssuedAt, tok.ExpiresAt = r.clk.Now().Add(skew+time.Minute), r.clk.Now().Add(skew+time.Minute+maxLife)
			return r.p.Mint(tok), true
		case authtest.CaseWrongAudience:
			tok.Audience = "another-service"
			return r.p.Mint(tok), true
		case authtest.CaseWrongIssuer:
			tok.Issuer = "https://other-idp.synthetic.invalid"
			return r.p.Mint(tok), true
		case authtest.CaseWrongTenant:
			tok.Tenant = "ten_not_served"
			return r.p.Mint(tok), true
		case authtest.CaseTamperedClaims:
			good := r.p.Mint(tok)
			evil := r.p.Mint(r.token("usr-evil", tenantA, "grp-approvers"))
			return tamper(good, evil), true
		case authtest.CaseAlgNone:
			tok.Alg = "none"
			return r.p.Mint(tok), true
		case authtest.CaseKeyConfusion:
			tok.Alg = "HS256"
			return r.p.Mint(tok), true
		case authtest.CaseUnknownKey:
			tok.Kid = "not-a-published-key"
			return r.p.Mint(tok), true
		case authtest.CaseTwoRoles:
			tok.Groups = []string{"grp-approvers", "grp-ops"}
			return r.p.Mint(tok), true
		case authtest.CaseUnknownRole:
			tok.Groups = []string{"grp-unmapped"}
			return r.p.Mint(tok), true
		case authtest.CaseOverlongLifetime:
			tok.ExpiresAt = tok.IssuedAt.Add(maxLife + time.Second)
			return r.p.Mint(tok), true
		}
		return "", false
	}
	return authtest.Harness{Auth: r.a, Issue: issue, Advance: r.clk.Advance,
		Valid: authtest.Identity{ID: "usr-valid", Tenant: tenantA, Role: session.RoleApprover}, Other: authtest.Identity{ID: "usr-other", Tenant: tenantB, Role: session.RoleEndUser},
		Lifetime: maxLife + skew}
}

// tamper puts the claims of one token under the header and signature of another.
func tamper(signed, claimsOf string) string {
	a, b := split(signed), split(claimsOf)
	return a[0] + "." + b[1] + "." + a[2]
}

func split(tok string) [3]string {
	var out [3]string
	i := 0
	for _, part := range []rune(tok) {
		if part == '.' {
			i++
			continue
		}
		out[i] += string(part)
	}
	return out
}

func TestTheAdapterPassesTheAuthenticatorConformanceSuiteWithES256(t *testing.T) {
	authtest.Run(t, harness(newRig(t, options{alg: "ES256"})))
}

func TestTheAdapterPassesTheAuthenticatorConformanceSuiteWithRS256(t *testing.T) {
	authtest.Run(t, harness(newRig(t, options{alg: "RS256"})))
}
