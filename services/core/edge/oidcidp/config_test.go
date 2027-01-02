package oidcidp_test

// TRU-RELEASE-2b (A2029; AGENT-16; INV-21): an adapter has no default of its own. Every setting is given, the staleness bound of an answer included, and an adapter that is missing one is not built. The
// directory takes no address that would send a credential in the clear. SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

func goodConfig(t *testing.T) oidcidp.Config {
	t.Helper()
	r := newRig(t, options{})
	dir, err := oidcidp.NewHTTPDirectory(r.p.DirectoryURL(), r.p.Server.Client(), func(context.Context) (string, error) { return "c", nil })
	if err != nil {
		t.Fatal(err)
	}
	return oidcidp.Config{Issuer: r.p.Issuer, Audience: r.p.Audience, Alg: "ES256", Tenants: []string{tenantA}, MaxLifetime: maxLife, Skew: skew, Clock: r.clk,
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: groupRoles}, Directory: dir, MaxAnswerAge: time.Minute, AnswerTimeout: timeout}
}

func TestAnAdapterThatIsMissingASettingIsNotBuilt(t *testing.T) {
	for name, edit := range map[string]func(*oidcidp.Config){
		"no issuer":              func(c *oidcidp.Config) { c.Issuer = "" },
		"no audience":            func(c *oidcidp.Config) { c.Audience = "" },
		"no algorithm":           func(c *oidcidp.Config) { c.Alg = "" },
		"HS256":                  func(c *oidcidp.Config) { c.Alg = "HS256" },
		"none":                   func(c *oidcidp.Config) { c.Alg = "none" },
		"ES384":                  func(c *oidcidp.Config) { c.Alg = "ES384" },
		"no tenant":              func(c *oidcidp.Config) { c.Tenants = nil },
		"an empty tenant":        func(c *oidcidp.Config) { c.Tenants = []string{""} },
		"no lifetime":            func(c *oidcidp.Config) { c.MaxLifetime = 0 },
		"a lifetime over 15 min": func(c *oidcidp.Config) { c.MaxLifetime = session.CeilingLifetime + time.Second },
		"a negative skew":        func(c *oidcidp.Config) { c.Skew = -1 },
		"a skew of the lifetime": func(c *oidcidp.Config) { c.Skew = c.MaxLifetime },
		"no clock":               func(c *oidcidp.Config) { c.Clock = nil },
		"no mapping":             func(c *oidcidp.Config) { c.Mapping = nil },
		"no directory":           func(c *oidcidp.Config) { c.Directory = nil },
		"a negative answer age":  func(c *oidcidp.Config) { c.MaxAnswerAge = -1 },
		"no bound on a question": func(c *oidcidp.Config) { c.AnswerTimeout = 0 },
		"a negative bound":       func(c *oidcidp.Config) { c.AnswerTimeout = -time.Second },
		"a typed nil mapping":    func(c *oidcidp.Config) { var m *oidcidp.GroupMapping; c.Mapping = m },
	} {
		c := goodConfig(t)
		edit(&c)
		if a, err := oidcidp.New(c); err == nil || a != nil {
			t.Errorf("%s: an adapter was built", name)
		}
	}
	if _, err := oidcidp.New(goodConfig(t)); err != nil {
		t.Fatalf("the good configuration: %v", err)
	}
}

// A group map must map to one of the four roles; an empty map and an unknown role are not a map.
func TestAGroupMapThatMapsNothingOrAnUnknownRoleIsNotUsable(t *testing.T) {
	for name, m := range map[string]oidcidp.GroupMapping{
		"no claim names":  {Roles: groupRoles},
		"no roles":        {TenantClaim: "tenant_id", GroupsClaim: "groups"},
		"an unknown role": {TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: map[string]session.Role{"g": "superuser"}},
		"an empty group":  {TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: map[string]session.Role{"": session.RoleOps}},
	} {
		c := goodConfig(t)
		c.Mapping = m
		if _, err := oidcidp.New(c); err == nil {
			t.Errorf("%s: an adapter was built", name)
		}
	}
}

// A directory address that would send the service credential in the clear to a host that is not this machine is not accepted, and neither is one with no scheme, a query or a credential in it.
func TestADirectoryAddressThatWouldSendTheCredentialInTheClearIsRefused(t *testing.T) {
	cred := func(context.Context) (string, error) { return "c", nil }
	for _, u := range []string{"http://idp.synthetic.invalid/dir", "ftp://idp.synthetic.invalid/dir", "idp.synthetic.invalid/dir", "", "https://user:pw@idp.synthetic.invalid/dir", "https://idp.synthetic.invalid/dir?x=1", "https://idp.synthetic.invalid/dir#f", "https:///dir"} {
		if _, err := oidcidp.NewHTTPDirectory(u, nil, cred); err == nil {
			t.Errorf("%q was accepted", u)
		}
	}
	for _, u := range []string{"https://idp.synthetic.invalid/dir", "http://127.0.0.1:9/dir", "http://localhost:9/dir", "http://[::1]:9/dir"} {
		if _, err := oidcidp.NewHTTPDirectory(u, nil, cred); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	if _, err := oidcidp.NewHTTPDirectory("https://idp.synthetic.invalid/dir", nil, nil); err == nil {
		t.Error("a directory with no credential source was built")
	}
}
