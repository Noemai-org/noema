package main

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// BEN-39 M2, the Architect's ruling A1743 (PERD §36.1, mTLS between the services; INV-12, AGENT-10): the core's side of the facade hop. All certificates and keys
// are SYNTHETIC, made at run time in a temporary directory (testPKI); none is committed.

type hopIDs struct{}

func (hopIDs) ID(prefix string) (string, error) { return prefix + "_synthetic", nil }

// hopRig is one hop listener over SYNTHETIC certificates, with a stub proposals handler that counts what reaches it, and an API that answers every path.
type hopRig struct {
	ts      *httptest.Server
	srv     *tlsServer
	ca      *x509.Certificate
	cliPair tls.Certificate
	reached atomic.Int32
}

func hopEnv(t *testing.T, caPEM, sc, sk []byte) Env {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	vals := map[string]string{EnvFacadeHopAddr: "127.0.0.1:0", EnvFacadeHopCertFile: write("server.pem", sc), EnvFacadeHopKeyFile: write("server.key", sk), EnvFacadeHopCAFile: write("ca.pem", caPEM)}
	return Env{Getenv: func(k string) string { return vals[k] }, ReadFile: os.ReadFile}
}

func newHopRig(t *testing.T) *hopRig {
	t.Helper()
	caPEM, sc, sk, cc, ck, ca := testPKI(t)
	r := &hopRig{ca: ca}
	pair, err := tls.X509KeyPair(cc, ck)
	if err != nil {
		t.Fatal(err)
	}
	r.cliPair = pair
	proposals := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		r.reached.Add(1)
		_, _ = io.WriteString(w, "proposals-stub")
	})
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "whole-api") })
	srv, err := newFacadeHopServer(hopEnv(t, caPEM, sc, sk), api, Components{Proposals: proposals}, hopIDs{})
	if err != nil || srv == nil {
		t.Fatalf("build: %v %v", srv, err)
	}
	r.srv = srv
	r.ts = httptest.NewUnstartedServer(srv.Handler)
	r.ts.TLS = srv.TLSConfig
	r.ts.StartTLS()
	t.Cleanup(r.ts.Close)
	return r
}

func (r *hopRig) client(certs ...tls.Certificate) *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(r.ca)
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: certs}}}
}

// A1743: a connection with no client certificate is refused at the handshake; no request of it is served. The test fails if one is.
func TestFacadeHopRefusesAConnectionWithoutAClientCertificate(t *testing.T) {
	r := newHopRig(t)
	resp, err := r.client().Post(r.ts.URL+"/v1/proposals", "application/json", strings.NewReader(`{}`))
	if err == nil {
		_ = resp.Body.Close()
		t.Fatalf("A1743: a connection without a client certificate was accepted and answered %d", resp.StatusCode)
	}
	if n := r.reached.Load(); n != 0 {
		t.Fatalf("A1743: the proposals handler was reached %d times without a client certificate", n)
	}
}

// A1743: a client certificate signed by another CA is refused too.
func TestFacadeHopRefusesACertificateOfAnotherCA(t *testing.T) {
	r := newHopRig(t)
	_, _, _, oc, ok, _ := testPKI(t)
	other, err := tls.X509KeyPair(oc, ok)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := r.client(other).Post(r.ts.URL+"/v1/proposals", "application/json", strings.NewReader(`{}`))
	if err == nil {
		_ = resp.Body.Close()
		t.Fatalf("A1743: a certificate of another CA was accepted and answered %d", resp.StatusCode)
	}
	if n := r.reached.Load(); n != 0 {
		t.Fatalf("A1743: the proposals handler was reached %d times with a certificate of another CA", n)
	}
}

// A1743, A1679: a client with a certificate of the configured CA reaches the agent routes, and only them: every other path is 404 on the hop.
func TestFacadeHopServesTheAgentRoutesOnly(t *testing.T) {
	r := newHopRig(t)
	c := r.client(r.cliPair)
	get := func(method, path string) (int, string) {
		req, _ := http.NewRequest(method, r.ts.URL+path, strings.NewReader(""))
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, rt := range [][2]string{{http.MethodPost, "/v1/proposals"}, {http.MethodGet, "/v1/proposals/prp_synthetic"}} {
		if code, body := get(rt[0], rt[1]); code != 200 || body != "proposals-stub" {
			t.Fatalf("%s %s: %d %q, want the proposals handler", rt[0], rt[1], code, body)
		}
	}
	for _, path := range []string{"/v1/turns", "/v1/conversations", "/healthz", "/readyz", "/"} {
		if code, body := get(http.MethodGet, path); code != 404 || strings.Contains(body, "whole-api") {
			t.Fatalf("GET %s on the hop: %d %q, want 404", path, code, body)
		}
	}
	if r.srv.ReadHeaderTimeout != headerTimeout || r.srv.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("the hop takes the public listener's header timeout and TLS 1.2 or later: %v %v", r.srv.ReadHeaderTimeout, r.srv.TLSConfig.MinVersion)
	}
}

// A1743: none of the four settings means no hop listener; some but not all refuses start and names every missing one, never a value; a hop with no edge refuses.
func TestFacadeHopSettingsAreAllOrNone(t *testing.T) {
	api := http.NotFoundHandler()
	none := Env{Getenv: func(string) string { return "" }, ReadFile: os.ReadFile}
	if s, err := newFacadeHopServer(none, api, Components{}, hopIDs{}); s != nil || err != nil {
		t.Fatalf("off: %v %v", s, err)
	}
	all := []string{EnvFacadeHopAddr, EnvFacadeHopCertFile, EnvFacadeHopKeyFile, EnvFacadeHopCAFile}
	for i, given := range all {
		env := Env{Getenv: func(k string) string {
			if k == given {
				return "/synthetic/value-" + k
			}
			return ""
		}, ReadFile: os.ReadFile}
		s, err := newFacadeHopServer(env, api, Components{}, hopIDs{})
		if s != nil || err == nil {
			t.Fatalf("partial %s: %v %v", given, s, err)
		}
		for j, name := range all {
			if j != i && !strings.Contains(err.Error(), name) {
				t.Fatalf("partial %s: %q does not name %s", given, err, name)
			}
		}
		if !strings.HasPrefix(err.Error(), "facade hop listener: ") || strings.Contains(err.Error(), "/synthetic/value-") {
			t.Fatalf("partial %s: %q does not name the hop listener, or carries a value", given, err)
		}
	}
	caPEM, sc, sk, _, _, _ := testPKI(t)
	if s, err := newFacadeHopServer(hopEnv(t, caPEM, sc, sk), nil, Components{}, hopIDs{}); s != nil || err == nil {
		t.Fatalf("a hop over a core with no edge: %v %v", s, err)
	}
}
