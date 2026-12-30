package main

// A2222 (REQ-SEC-001, REQ-API-004, REQ-TRU-017; INV-12, INV-16, INV-17; A2029, A2022): the rig of the login service's tests. One service over a SYNTHETIC registry on a clock the test moves,
// served by two real HTTP servers (the directory and the console's endpoints), and the core's own adapter (edge/oidcidp) over them. No part of the adapter is replaced by a mock. Every key is
// made per test and never stored; every person, tenant and credential is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var rigEpoch = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

const (
	tenantA       = "ten_synthA"
	tenantB       = "ten_synthB"
	coreAudience  = "noema-core-synthetic"
	issuerURL     = "https://idp.synthetic.invalid/bench"
	clientID      = "console-synthetic"
	clientSecret  = "synthetic-client-secret+not/a=secret!"
	credential    = "synthetic-directory-credential-not-a-secret"
	redirectOne   = "https://console.synthetic.invalid/console/v1/login/callback"
	redirectTwo   = "https://console2.synthetic.invalid/console/v1/login/callback"
	kid           = "bench-k1"
	groupsClaim   = "roles"
	idTokenTTL    = 5 * time.Minute
	codeTTL       = 60 * time.Second
	maxPending    = 4
	answerTimeout = 500 * time.Millisecond // real time: the transport is a loopback socket
)

// registry is the SYNTHETIC registry of every test.
const registryTemplate = `{"label":"SYNTHETIC","tenants":{
 "ten_synthA":{
  "usr_ops1":{"name":"ops-one","active":true,"groups":["ops"],"amr":["pwd","otp"]},
  "usr_appr1":{"name":"approver-one","active":true,"groups":["approver"],"amr":["pwd"]},
  "usr_cust1":{"name":"enduser-one","active":true,"groups":["__END_USER__"],"amr":["pwd"]},
  "usr_gone1":{"name":"left-the-company","active":false,"groups":["ops"],"amr":["pwd"]},
  "usr_staff1":{"name":"no-mapped-group","active":true,"groups":["staff"],"amr":["pwd"]}},
 "ten_synthB":{
  "usr_opsb1":{"name":"ops-of-b","active":true,"groups":["ops"],"amr":["pwd"]}}}}`

// registry is the SYNTHETIC registry with the end user's group named by the session's own wire name.
var registry = strings.ReplaceAll(registryTemplate, "__END_USER__", string(session.RoleEndUser))

// roleOf maps each role's group name to the role: the four roles of a session, by their wire names.
var roleOf = func() map[string]session.Role {
	m := map[string]session.Role{}
	for _, r := range []session.Role{session.RoleEndUser, session.RoleOps, session.RoleApprover, session.RoleAudit} {
		m[string(r)] = r
	}
	return m
}()

type rig struct {
	t         *testing.T
	dir       string
	clk       *clock.Manual
	key       *ecdsa.PrivateKey
	svc       *Service
	usersPath string
	directory *httptest.Server
	console   *httptest.Server
	core      *oidcidp.Authority
	cfg       Config

	mu   sync.Mutex
	gate chan struct{}
}

type rigOptions struct {
	maxAnswerAge time.Duration
	tweak        func(*Config)
}

func newRig(t *testing.T, o rigOptions) *rig {
	t.Helper()
	r := &rig{t: t, dir: t.TempDir(), clk: clock.NewManual(rigEpoch)}
	var err error
	if r.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	pk8, err := x509.MarshalPKCS8PrivateKey(r.key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, "private.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600); err != nil {
		t.Fatal(err)
	}
	r.usersPath = filepath.Join(r.dir, "users.json")
	r.setRegistry(registry)
	r.cfg = Config{Profile: "test", Issuer: issuerURL, Kid: kid, Key: r.key, Credential: credential, ClientID: clientID, ClientSecret: clientSecret, Redirects: []string{redirectOne, redirectTwo},
		GroupsClaim: groupsClaim, Users: func() (Users, error) { return LoadUsers(r.usersPath) }, IDTokenTTL: idTokenTTL, CodeTTL: codeTTL, MaxPending: maxPending, Clock: r.clk}
	if o.tweak != nil {
		o.tweak(&r.cfg)
	}
	if r.svc, err = NewService(r.cfg); err != nil {
		t.Fatal(err)
	}
	r.directory = httptest.NewServer(http.HandlerFunc(r.serveDirectory))
	r.console = httptest.NewServer(r.svc.ConsoleHandler())
	t.Cleanup(r.directory.Close)
	t.Cleanup(r.console.Close)
	r.core = r.newCore(o.maxAnswerAge, func(context.Context) (string, error) { return credential, nil })
	if err := r.core.LoadKeys(r.svc.KeysDocument()); err != nil {
		t.Fatalf("the core's adapter cannot load the service's key set: %v", err)
	}
	return r
}

func (r *rig) setRegistry(doc string) {
	r.t.Helper()
	if err := os.WriteFile(r.usersPath, []byte(doc), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// serveDirectory is the service's directory handler, held back while a test holds the gate (a slow provider).
func (r *rig) serveDirectory(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	g := r.gate
	r.mu.Unlock()
	if g != nil {
		select {
		case <-g:
		case <-req.Context().Done():
			return
		}
	}
	r.svc.DirectoryHandler().ServeHTTP(w, req)
}

// hold makes the directory wait until the returned function is called.
func (r *rig) hold() (release func()) {
	g := make(chan struct{})
	r.mu.Lock()
	r.gate = g
	r.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(g) }) }
}

// newCore is the core's own adapter, configured as cmd/core configures it from NOEMA_IDP_*, over the rig's directory.
func (r *rig) newCore(maxAge time.Duration, cred func(context.Context) (string, error)) *oidcidp.Authority {
	r.t.Helper()
	dir, err := oidcidp.NewHTTPDirectory(r.directory.URL+"/directory", nil, cred)
	if err != nil {
		r.t.Fatal(err)
	}
	roles := roleOf
	a, err := oidcidp.New(oidcidp.Config{Issuer: issuerURL, Audience: coreAudience, Alg: "ES256", Tenants: []string{tenantA, tenantB}, MaxLifetime: session.CeilingLifetime, Skew: 30 * time.Second, Clock: r.clk,
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: groupsClaim, Roles: roles}, Directory: dir, MaxAnswerAge: maxAge, AnswerTimeout: answerTimeout})
	if err != nil {
		r.t.Fatal(err)
	}
	return a
}

// issue runs the `issue` command for the rig's key and returns its token. extra overrides or adds flags.
func (r *rig) issue(extra ...string) (string, error) {
	r.t.Helper()
	args := []string{"issue", "-key", filepath.Join(r.dir, "private.pem"), "-kid", kid, "-aud", coreAudience, "-tenant", tenantA, "-principal", "usr_ops1", "-role", "ops", "-ttl", "5m", "-iss", issuerURL}
	args = override(args, extra)
	var out bytes.Buffer
	err := run(args, &out, r.clk)
	return strings.TrimSpace(out.String()), err
}

// override replaces the value of each flag that extra repeats (a flag and its value are two words) and appends the rest.
func override(args, extra []string) []string {
	out := append([]string(nil), args...)
	for i := 0; i < len(extra); i++ {
		flagName := extra[i]
		val := ""
		if i+1 < len(extra) {
			val = extra[i+1]
		}
		replaced := false
		for j := 0; j+1 < len(out); j++ {
			if out[j] == flagName {
				out[j+1], replaced = val, true
				break
			}
		}
		if !replaced {
			out = append(out, flagName, val)
		}
		i++
	}
	return out
}

// setClock is a clock a test can set anywhere, backwards too, which clock.Manual (time never runs backwards) cannot.
type setClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *setClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *setClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

func (c *setClock) After(time.Duration) <-chan time.Time { return make(chan time.Time) }
