package web_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// fakeHandoffs is the handoff read side: what the console_read login answers (the real read is tested in console/read on a real database).
type fakeHandoffs struct {
	mu       sync.Mutex
	page     read.HandoffPage
	err      error
	waiting  int
	countErr error
	calls    []handoffCall
}

type handoffCall struct {
	unopened bool
	before   int64
	size     int
}

func (f *fakeHandoffs) Handoffs(_ context.Context, _ clock.Clock, unopened bool, before int64, size int) (read.HandoffPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, handoffCall{unopened, before, size})
	return f.page, f.err
}

func (f *fakeHandoffs) HandoffsWaiting(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waiting, f.countErr
}

func (f *fakeHandoffs) set(p read.HandoffPage, waiting int) {
	p.Waiting = waiting // the real read gives the list and the count from one transaction
	f.mu.Lock()
	f.page, f.waiting, f.err, f.countErr = p, waiting, nil, nil
	f.mu.Unlock()
}

// fakeOps is the control plane as the console reaches it: it records what it was asked and answers as told. Its tests (and the real route's) are in console/forward and cmd/ops.
type fakeOps struct {
	mu    sync.Mutex
	calls []opsCall
	open  forward.Opening
	err   error
}

type opsCall struct{ tenant, ref, token string }

func (f *fakeOps) OpenHandoff(_ context.Context, tenantID, ref, bearer string) (forward.Opening, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, opsCall{tenantID, ref, bearer})
	return f.open, f.err
}

func (f *fakeOps) seen() []opsCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]opsCall(nil), f.calls...)
}

type fakeWords map[string]string

func (w fakeWords) Reason(code string) (string, bool) { s, ok := w[code]; return s, ok }

const tenant = "ten_bench1"

var t0 = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

type tclock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *tclock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *tclock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.Now().Add(d)
	return ch
}
func (c *tclock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

var _ clock.Clock = (*tclock)(nil)

// fakeShell is the read side: what the database's console_read login would answer (the real one is tested in platform/db).
type fakeShell struct {
	mu  sync.Mutex
	val read.Shell
	err error
}

func (f *fakeShell) Shell(context.Context) (read.Shell, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.val, f.err
}
func (f *fakeShell) set(s read.Shell, err error) { f.mu.Lock(); f.val, f.err = s, err; f.mu.Unlock() }

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *logBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

const groupMap = `{"groups":{"noema-ops":"ops","noema-stoppers":"ops","noema-approvers":"approver","noema-audit":"audit"},"permissions":{"noema-ops":["mode.change","brake.engage","brake.clear","handoff.open"],"noema-stoppers":["brake.engage"]}}`

type rig struct {
	t        *testing.T
	srv      *httptest.Server
	idp      *idptest.Provider
	clk      *tclock
	sessions *session.Store
	shell    *fakeShell
	handoffs *fakeHandoffs
	ops      *fakeOps
	pending  *actions.Store
	login    *oidc.Client
	logs     *logBuf
	pool     *x509.CertPool
}

const (
	absolute = time.Hour
	idle     = 10 * time.Minute
)

func newRig(t *testing.T) *rig { return newRigWith(t, rigOpts{}) }

// rigOpts add the write side of slice 2: the actions, the ops process and the settings the capabilities screen reads. All SYNTHETIC fakes; the real ones are tested in their own packages.
type rigOpts struct {
	actions bool
	ops     *fakeOps
	reads   *fakeReads
	mutate  func(*web.Config)
}

func newRigWith(t *testing.T, o rigOpts) *rig {
	t.Helper()
	clk := &tclock{t: t0}
	idp := idptest.New(idptest.Options{Alg: "ES256", Tenant: tenant, Now: clk.Now})
	t.Cleanup(idp.Close)
	for name, p := range map[string]idptest.Person{
		"ops-person":      {Subject: "usr_opsone", Groups: []string{"noema-ops"}, AuthAgo: 30 * time.Second, Permissions: []string{"handoff.open"}},
		"ops-other":       {Subject: "usr_opstwo", Groups: []string{"noema-ops"}, AuthAgo: 30 * time.Second, Permissions: []string{"handoff.open"}},
		"approver-person": {Subject: "usr_appone", Groups: []string{"noema-approvers"}, AuthAgo: 30 * time.Second},
		"audit-person":    {Subject: "usr_audone", Groups: []string{"noema-audit"}, AuthAgo: 30 * time.Second},
		"wrong-group":     {Subject: "usr_nogrp1", Groups: []string{"everyone"}, AuthAgo: 30 * time.Second},
		"no-groups":       {Subject: "usr_nogrp2", AuthAgo: 30 * time.Second},
		"two-roles":       {Subject: "usr_tworol", Groups: []string{"noema-ops", "noema-audit"}, AuthAgo: 30 * time.Second},
		"stop-person":     {Subject: "usr_stoppe", Groups: []string{"noema-stoppers"}, AuthAgo: 30 * time.Second},
		"wrong-tenant":    {Subject: "usr_wrongt", Groups: []string{"noema-ops"}, Tenant: "ten_other1", AuthAgo: 30 * time.Second},
	} {
		idp.AddPerson(name, p)
	}
	srv := httptest.NewUnstartedServer(nil)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	cb := srv.URL + "/console/v1/login/callback"
	cl, err := oidc.New(oidc.Config{
		ActionRedirectURI: srv.URL + "/console/v1/actions/callback",
		Issuer:            idp.Issuer(), ClientID: idp.ClientID, ClientSecret: idp.ClientSecret, RedirectURI: cb, AuthorizeURL: idp.AuthorizeURL(), TokenURL: idp.TokenURL(),
		Alg: "ES256", GroupsClaim: "groups", TenantID: tenant, Keys: idp.KeysJSON(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second,
		PendingTTL: 2 * time.Minute, MaxPending: 50, Timeout: 5 * time.Second, HTTP: idp.HTTPClient(), Clock: clk,
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := session.New(session.Config{Clock: clk, Absolute: absolute, Idle: idle, Max: 50, MaxPerPrincipal: 2})
	if err != nil {
		t.Fatal(err)
	}
	am, err := access.Load(strings.NewReader(groupMap))
	if err != nil {
		t.Fatal(err)
	}
	sh := &fakeShell{val: read.Shell{TenantName: "Synthetic bench tenant", Synthetic: true}}
	logs := &logBuf{}
	cfg := web.Config{
		Origin: srv.URL, TenantID: tenant, Clock: clk, Sessions: store, Login: cl, Access: am, Shell: sh,
		Handoffs: hs, Reasons: fakeWords{"demo.reason.stale": "The evidence was too old to act on."}, Actions: pend, ActionLogin: cl, Ops: ops, PageSize: 25, PageSizeMax: 50,
		Bundle:    fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Noema console</title>")}, "app.js": {Data: []byte("export {}")}, "tokens.css": {Data: []byte(":root{}")}},
		Heartbeat: 15, Refresh: 10, SessionAbsolute: absolute, PendingLogin: 2 * time.Minute,
		Log: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	if o.actions {
		mgr, err := actions.New(actions.Config{Clock: clk, SignIn: cl, Ops: o.ops, TenantID: tenant, Pending: 5 * time.Minute, FreshAge: 5 * time.Minute, MaxPending: 20})
		if err != nil {
			t.Fatal(err)
		}
		cfg.Actions, cfg.Ops, cfg.Settings, cfg.HistoryPerCapability = mgr, o.ops, o.reads, 10
	}
	if o.mutate != nil {
		o.mutate(&cfg)
	}
	h, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = h
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	pool.AddCert(idp.Server.Certificate())
	return &rig{t: t, srv: srv, idp: idp, clk: clk, sessions: store, shell: sh, handoffs: hs, ops: ops, pending: pend, login: cl, logs: logs, pool: pool}
}

// browser is one person's browser: its own cookie jar, no automatic redirect.
type browser struct {
	t  *testing.T
	r  *rig
	c  *http.Client
	jr *cookiejar.Jar
}

func (r *rig) browser() *browser {
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{TLSClientConfig: r.tlsConfig()}
	c := &http.Client{Jar: jar, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 10 * time.Second}
	return &browser{t: r.t, r: r, c: c, jr: jar}
}

func (b *browser) do(method, path string, hdr map[string]string, body string) *resp {
	b.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	u := path
	if strings.HasPrefix(path, "/") {
		u = b.r.srv.URL + path
	}
	req, err := http.NewRequest(method, u, rd)
	if err != nil {
		b.t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	bs, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return &resp{Response: res, Body: string(bs)}
}

type resp struct {
	*http.Response
	Body string
}

func (b *browser) get(path string) *resp { return b.do("GET", path, nil, "") }

var pickRe = regexp.MustCompile(`href="(/authorize/pick\?[^"]+)"`)

// signIn runs the whole flow for one synthetic person and returns the answer of the callback.
func (b *browser) signIn(person string) *resp {
	b.t.Helper()
	start := b.get("/console/v1/login")
	if start.StatusCode != 302 {
		b.t.Fatalf("login answered %d", start.StatusCode)
	}
	page := b.get(start.Header.Get("Location"))
	m := pickRe.FindStringSubmatch(page.Body)
	if m == nil {
		b.t.Fatalf("no picker: %d %s", page.StatusCode, page.Body)
	}
	href := strings.ReplaceAll(m[1], "&amp;", "&")
	pu, _ := url.Parse(href)
	q := pu.Query()
	q.Set("person", person)
	pick := b.get(b.r.idp.Server.URL + pu.Path + "?" + q.Encode())
	if pick.StatusCode != 302 {
		b.t.Fatalf("the provider answered %d", pick.StatusCode)
	}
	return b.get(pick.Header.Get("Location"))
}

func (b *browser) sessionJSON() *resp { return b.get("/console/v1/session") }

func (r *rig) tlsConfig() *tls.Config {
	return &tls.Config{RootCAs: r.pool, MinVersion: tls.VersionTLS12}
}

func webNewEmpty() (http.Handler, error) { return web.New(web.Config{}) }

func headerText(r *resp) string {
	var b strings.Builder
	for k, v := range r.Header {
		b.WriteString(k + ": " + strings.Join(v, ",") + "\n")
	}
	return b.String()
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
