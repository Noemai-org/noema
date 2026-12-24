package oidcidp_test

// TRU-RELEASE-2b (A2029; REQ-SEC-001, REQ-API-004, REQ-TRU-017 (b) and (d); INV-12, INV-16, INV-17): the rig of the OIDC adapter's tests. One bench provider, one adapter over it on a clock the test moves, and
// the tokens of every case. All keys are made per test and all data is SYNTHETIC (AGENT-25).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

var epoch = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

const (
	tenantA = "ten_synthA"
	tenantB = "ten_synthB"
	maxLife = 10 * time.Minute
	skew    = 30 * time.Second
	timeout = 400 * time.Millisecond // the bound on one question to the provider, real time (the transport is a loopback socket)
)

var groupRoles = map[string]session.Role{"grp-approvers": session.RoleApprover, "grp-customers": session.RoleEndUser, "grp-ops": session.RoleOps, "grp-audit": session.RoleAudit}

type rig struct {
	t    *testing.T
	p    *idptest.Provider
	clk  *testClock
	a    *oidcidp.Authority
	cred string
	o    options
}

type options struct {
	alg          string
	maxAnswerAge time.Duration
	tenants      []string
}

type oidcAuthority = oidcidp.Authority

func newRig(t *testing.T, o options) *rig {
	t.Helper()
	if o.alg == "" {
		o.alg = "ES256"
	}
	if o.tenants == nil {
		o.tenants = []string{tenantA, tenantB}
	}
	r := &rig{t: t, p: idptest.New(t, o.alg), clk: &testClock{now: epoch}, cred: "synthetic-service-credential-not-a-secret", o: o}
	var err error
	if r.a, err = r.config(); err != nil {
		t.Fatal(err)
	}
	if err := r.a.LoadKeys(r.p.Keys()); err != nil {
		t.Fatal(err)
	}
	return r
}

// config builds an adapter over the rig's provider, with no keys loaded.
func (r *rig) config() (*oidcidp.Authority, error) {
	dir, err := oidcidp.NewHTTPDirectory(r.p.DirectoryURL(), r.p.Server.Client(), func(context.Context) (string, error) { return r.cred, nil })
	if err != nil {
		return nil, err
	}
	return oidcidp.New(oidcidp.Config{Issuer: r.p.Issuer, Audience: r.p.Audience, Alg: r.o.alg, Tenants: r.o.tenants, MaxLifetime: maxLife, Skew: skew, Clock: r.clk,
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: groupRoles}, Directory: dir, MaxAnswerAge: r.o.maxAnswerAge, AnswerTimeout: timeout})
}

// oidcNew is an adapter of the rig's configuration that holds no keys.
func oidcNew(t *testing.T, r *rig) (*oidcidp.Authority, error) {
	t.Helper()
	return r.config()
}

// token is a valid token of subject in tenant for the group, issued now.
func (r *rig) token(subject, tenant string, groups ...string) idptest.Token {
	return idptest.Token{Subject: subject, Tenant: tenant, Groups: groups, IssuedAt: r.clk.Now(), ExpiresAt: r.clk.Now().Add(maxLife)}
}

// errCred is the failure of a credential source.
var errCred = errorString("synthetic: the credential cannot be read")

type errorString string

func (e errorString) Error() string { return string(e) }

// configWith is config with another credential source.
func (r *rig) configWith(cred func(context.Context) (string, error)) (*oidcidp.Authority, error) {
	dir, err := oidcidp.NewHTTPDirectory(r.p.DirectoryURL(), r.p.Server.Client(), cred)
	if err != nil {
		return nil, err
	}
	return oidcidp.New(oidcidp.Config{Issuer: r.p.Issuer, Audience: r.p.Audience, Alg: r.o.alg, Tenants: r.o.tenants, MaxLifetime: maxLife, Skew: skew, Clock: r.clk,
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: groupRoles}, Directory: dir, MaxAnswerAge: r.o.maxAnswerAge, AnswerTimeout: timeout})
}

// testClock is the adapter's clock in these tests: it moves forward by Advance and anywhere by Set, which clock.Manual (time never runs backwards) cannot, and a test of a clock jump needs it.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

func (c *testClock) After(time.Duration) <-chan time.Time { return make(chan time.Time) }
