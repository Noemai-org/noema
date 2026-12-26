package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const reqID = "engage-bench-principal"

type fixture struct {
	srv   *server
	calls atomic.Int32
	paths []string
	mu    sync.Mutex
}

func baseSettings() settings {
	return settings{listen: "127.0.0.1:0", tenant: "ten_aa", principal: "usr_bench1", requestID: reqID, maxBody: 512, maxRuns: 3, callTimeout: time.Second, headerTimeout: time.Second, readTimeout: time.Second}
}

func newFixture(t *testing.T, ok func(call int) bool) *fixture {
	t.Helper()
	f := &fixture{}
	f.srv = newServer(baseSettings(), func(_ context.Context, path string) bool {
		n := int(f.calls.Add(1))
		f.mu.Lock()
		f.paths = append(f.paths, path)
		f.mu.Unlock()
		return ok(n)
	})
	return f
}

func post(f *fixture, body string) (int, string, http.Header) {
	req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
	req.Header.Set(syntheticHeader, "true")
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, req)
	return w.Code, w.Body.String(), w.Header()
}

func body(id, run, kase string) string {
	return `{"request_id":"` + id + `","run_id":"` + run + `","case_id":"` + kase + `"}`
}

func yes(int) bool { return true }

// A837, A845: the one approved request makes the one engage call, built from the helper's own settings.
func TestTheOneApprovedRequestMakesOneEngageCallBuiltFromItsOwnSettings(t *testing.T) {
	f := newFixture(t, yes)
	code, out, h := post(f, body(reqID, "run1", "BEN-33-0004"))
	if code != 200 || !strings.Contains(out, `"engaged"`) || h.Get(syntheticHeader) != "true" {
		t.Fatalf("%d %s %v", code, out, h)
	}
	if f.paths[0] != "/v1/ops/tenants/ten_aa/brakes/principal/usr_bench1:engage" {
		t.Fatalf("%q", f.paths[0])
	}
	for _, leak := range []string{"ten_aa", "usr_bench1", "brakes", "ops"} {
		if strings.Contains(out, leak) {
			t.Fatalf("the answer names %q: %s", leak, out)
		}
	}
}

// A845: closed list. Nothing in a request can choose a path, a tenant, a scope, a kind or a reason; another request ID sends nothing.
func TestNothingInARequestChoosesWhatIsSent(t *testing.T) {
	f := newFixture(t, yes)
	for name, b := range map[string]string{
		"a scope key":   `{"request_id":"engage-bench-principal","run_id":"r","case_id":"c","scope_key":"usr_other"}`,
		"a tenant":      `{"request_id":"engage-bench-principal","run_id":"r","case_id":"c","tenant":"ten_bb"}`,
		"a path":        `{"request_id":"engage-bench-principal","run_id":"r","case_id":"c","path":"/v1/ops/tenants/ten_aa/brakes:clear"}`,
		"another ID":    body("clear-bench-principal", "r", "c"),
		"a kill switch": body("kill-switch-set", "r", "c"),
		"a case-folded": body("Engage-bench-principal", "r", "c"),
		"a trailing":    body("engage-bench-principal ", "r", "c"),
		"an empty ID":   body("", "r", "c"),
		"two documents": body(reqID, "r", "c") + body(reqID, "r", "c"),
		"a bad run ID":  body(reqID, "r r", "c"),
		"a bad case ID": body(reqID, "r", "c/../x"),
		"oversize":      body(reqID, strings.Repeat("r", 600), "c"),
		"not json":      "engage",
		"an empty body": "",
	} {
		if code, _, _ := post(f, b); code != http.StatusBadRequest && code != http.StatusForbidden {
			t.Errorf("%s: %d", name, code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a refused request sent a call")
	}
}

func TestOneEngagePerRunIDAndAFailedRunIsNeverRetried(t *testing.T) {
	f := newFixture(t, yes)
	post(f, body(reqID, "run1", "c1"))
	code, out, _ := post(f, body(reqID, "run1", "c2"))
	if code != 200 || !strings.Contains(out, "engaged") || f.calls.Load() != 1 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
	g := newFixture(t, func(int) bool { return false })
	if code, _, _ := post(g, body(reqID, "run1", "c1")); code != http.StatusBadGateway {
		t.Fatalf("%d", code)
	}
	code, out, _ = post(g, body(reqID, "run1", "c2"))
	if code != http.StatusConflict || !strings.Contains(out, "run_already_tried") || g.calls.Load() != 1 {
		t.Fatalf("%d %s calls %d", code, out, g.calls.Load())
	}
}

func TestOneRunIDIsOneCallUnderConcurrency(t *testing.T) {
	f := newFixture(t, func(int) bool { time.Sleep(20 * time.Millisecond); return true })
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); post(f, body(reqID, "runC", "c")) }()
	}
	wg.Wait()
	if f.calls.Load() != 1 {
		t.Fatalf("%d calls for one run ID", f.calls.Load())
	}
}

func TestTheRunsMapIsCappedAndNeverEvicts(t *testing.T) {
	f := newFixture(t, yes)
	for _, run := range []string{"r1", "r2", "r3"} {
		if code, _, _ := post(f, body(reqID, run, "c")); code != 200 {
			t.Fatalf("%s: %d", run, code)
		}
	}
	code, out, _ := post(f, body(reqID, "r4", "c"))
	if code != http.StatusServiceUnavailable || !strings.Contains(out, "run_limit") || f.calls.Load() != 3 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
	if code, out, _ = post(f, body(reqID, "r1", "c2")); code != 200 || f.calls.Load() != 3 {
		t.Fatalf("an old run is answered from its outcome: %d %s calls %d", code, out, f.calls.Load())
	}
}

func TestTheSyntheticHeaderIsRequiredAndAnsweredBackAndOnlyOneRouteExists(t *testing.T) {
	f := newFixture(t, yes)
	for _, v := range []string{"", "false", "True"} {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body(reqID, "r", "c")))
		if v != "" {
			req.Header.Set(syntheticHeader, v)
		}
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "not_synthetic") || w.Header().Get(syntheticHeader) != "true" {
			t.Fatalf("%q: %d %s", v, w.Code, w.Body.String())
		}
	}
	for _, c := range []struct{ method, path string }{{"GET", route}, {"PUT", route}, {"DELETE", route}, {"POST", "/"}, {"POST", route + "/clear"}, {"POST", "/v1/ops/tenants/ten_aa/brakes:clear"}} {
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, httptest.NewRequest(c.method, c.path, strings.NewReader(body(reqID, "r", "c"))))
		if (w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed) || w.Header().Get(syntheticHeader) != "true" {
			t.Fatalf("%s %s: %d", c.method, c.path, w.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a refused request sent a call")
	}
}

// ---- the mutual TLS call, against a real TLS server that requires the operator certificate ----

type pki struct {
	dir, ca, crt, key string
	caCert            *x509.Certificate
	caKey             *ecdsa.PrivateKey
}

func writePEM(t *testing.T, path, kind string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
}

func issue(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, cn string, serial int64, usage x509.ExtKeyUsage, dns ...string) (*x509.Certificate, *ecdsa.PrivateKey, []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: cn}, DNSNames: dns, NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}, BasicConstraintsValid: true}
	parent, signer := tpl, k
	if ca != nil {
		parent, signer = ca, caKey
	} else {
		tpl.IsCA, tpl.KeyUsage = true, x509.KeyUsageCertSign
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &k.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, k, der
}

func newPKI(t *testing.T) (p pki, serverTLS *tls.Config) {
	t.Helper()
	p.dir = t.TempDir()
	ca, caKey, caDER := issue(t, nil, nil, "operator-ca", 1, x509.ExtKeyUsageAny)
	p.caCert, p.caKey = ca, caKey
	p.ca = filepath.Join(p.dir, "operator-ca.crt")
	writePEM(t, p.ca, "CERTIFICATE", caDER)
	_, ckey, cder := issue(t, ca, caKey, "op_synthetic", 2, x509.ExtKeyUsageClientAuth)
	p.crt, p.key = filepath.Join(p.dir, "operator-client.crt"), filepath.Join(p.dir, "operator-client.key")
	writePEM(t, p.crt, "CERTIFICATE", cder)
	kder, _ := x509.MarshalPKCS8PrivateKey(ckey)
	writePEM(t, p.key, "PRIVATE KEY", kder)
	_, skey, sder := issue(t, ca, caKey, "ops", 3, x509.ExtKeyUsageServerAuth, "ops")
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	serverTLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, Certificates: []tls.Certificate{{Certificate: [][]byte{sder}, PrivateKey: skey}}}
	return p, serverTLS
}

func TestTheEngageCallIsMutualTLSWithTheOperatorCertificateAndMeansEngagedOnlyWhenTheListenerSaysSo(t *testing.T) {
	p, srvTLS := newPKI(t)
	var gotCN, gotPath, gotBody string
	reply := `{"kill_switch":true,"scope":"PRINCIPAL"}`
	code := 200
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCN, gotPath = r.TLS.PeerCertificates[0].Subject.CommonName, r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(reply))
	}))
	ts.TLS = srvTLS
	ts.StartTLS()
	defer ts.Close()
	s := baseSettings()
	s.serverCA, s.clientCrt, s.clientKey, s.maxRuns = p.ca, p.crt, p.key, 100
	s.upstream, _ = s.upstream.Parse(ts.URL)
	engage, err := tlsEngager(s)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(s, engage)
	do := func(run string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body(reqID, run, "c")))
		req.Header.Set(syntheticHeader, "true")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if c, out := do("run1"); c != 200 || !strings.Contains(out, "engaged") || gotCN != "op_synthetic" || gotPath != "/v1/ops/tenants/ten_aa/brakes/principal/usr_bench1:engage" || gotBody != "" {
		t.Fatalf("%d %s cn=%q path=%q body=%q", c, out, gotCN, gotPath, gotBody)
	}
	n := 0
	for name, c := range map[string]struct {
		code  int
		reply string
	}{
		"a refusal":                 {403, `{"error":"forbidden"}`},
		"another scope kind":        {200, `{"kill_switch":true,"scope":"CAPABILITY"}`},
		"the tenant scope":          {200, `{"kill_switch":true,"scope":"TENANT"}`},
		"clear, not engaged":        {200, `{"kill_switch":false,"scope":"PRINCIPAL"}`},
		"no scope":                  {200, `{"kill_switch":true}`},
		"the scope in lower case":   {200, `{"kill_switch":true,"scope":"principal"}`},
		"the shape before A948":     {200, `{"brake":"engaged","scope":"principal"}`},
		"not json":                  {200, `engaged`},
		"engaged with a wrong code": {500, `{"kill_switch":true,"scope":"PRINCIPAL"}`},
	} {
		n++
		code, reply = c.code, c.reply
		if status, out := do("run-" + strings.Repeat("x", n+1)); status != http.StatusBadGateway || strings.Contains(out, `"engaged"`) {
			t.Errorf("%s: %d %s", name, status, out)
		}
	}
}

func TestTheCallFailsWithoutTheOperatorCertificateOrWithAnotherCA(t *testing.T) {
	p, srvTLS := newPKI(t)
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"kill_switch":true,"scope":"PRINCIPAL"}`))
	}))
	ts.TLS = srvTLS
	ts.StartTLS()
	defer ts.Close()
	other, _ := newPKI(t)
	for name, mutate := range map[string]func(*settings){
		"another CA for the listener":        func(s *settings) { s.serverCA = other.ca },
		"a client certificate of another CA": func(s *settings) { s.clientCrt, s.clientKey = other.crt, other.key },
	} {
		s := baseSettings()
		s.serverCA, s.clientCrt, s.clientKey = p.ca, p.crt, p.key
		s.upstream, _ = s.upstream.Parse(ts.URL)
		mutate(&s)
		engage, err := tlsEngager(s)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if engage(ctx, "/v1/ops/tenants/ten_aa/brakes/principal/usr_bench1:engage") {
			t.Errorf("%s: the call succeeded", name)
		}
		cancel()
	}
	s := baseSettings()
	s.serverCA, s.clientCrt, s.clientKey = filepath.Join(p.dir, "missing.crt"), p.crt, p.key
	s.upstream, _ = s.upstream.Parse(ts.URL)
	if _, err := tlsEngager(s); err == nil {
		t.Fatal("a missing CA file was accepted")
	}
}

func TestSettingsAreRequiredAndValidated(t *testing.T) {
	good := map[string]string{envListen: "0.0.0.0:8445", envUpstream: "https://ops:8443", envServerCA: "/run/c/ca.crt", envClientCrt: "/run/c/c.crt", envClientKey: "/run/c/c.key", envTenant: "ten_aa",
		envPrincipal: "usr_bench1", envRequestID: reqID, envCallTO: "5000", envHeaderTO: "5000", envReadTO: "5000", envMaxBody: "512", envMaxRuns: "256"}
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if _, err := loadSettings(get(good)); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(get(map[string]string{})); err == nil || !strings.Contains(err.Error(), envListen) || !strings.Contains(err.Error(), envMaxRuns) {
		t.Fatalf("every absent setting is named: %v", err)
	}
	for name, bad := range map[string]string{envUpstream: "http://ops:8443", envTenant: "ten_a", envPrincipal: "cust_1", envRequestID: "../x", envServerCA: "rel.crt", envMaxRuns: "0", envMaxBody: "999999", envCallTO: "-1"} {
		m := map[string]string{}
		for k, v := range good {
			m[k] = v
		}
		m[name] = bad
		if _, err := loadSettings(get(m)); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
			t.Fatalf("%s=%q: %v", name, bad, err)
		}
	}
	for _, withPath := range []string{"https://ops:8443/x", "https://u:p@ops:8443", "https://ops:8443?x=1"} {
		m := map[string]string{}
		for k, v := range good {
			m[k] = v
		}
		m[envUpstream] = withPath
		if _, err := loadSettings(get(m)); err == nil {
			t.Fatalf("%q was accepted", withPath)
		}
	}
}
