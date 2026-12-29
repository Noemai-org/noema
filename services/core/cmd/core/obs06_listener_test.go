package main

// OBS-06 · REQ-OBS-001 (the gate metrics are scrapeable), INV-29 (mutual TLS between the services; no shared bearer token), SEC (no plain-HTTP listener on a production profile; the public edge never
// serves the metrics), AGENT-13 (no secret or value in an error), AGENT-16 (no default setting). The metrics endpoint is its own mutual-TLS listener: it is off unless its four settings are given.
// All keys and certificates are SYNTHETIC and made here.

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func metricsEnv(m map[string]string, files mtlsFiles) Env {
	vals := map[string]string{EnvMetricsAddr: "127.0.0.1:0", EnvMetricsCertFile: files.cert, EnvMetricsKeyFile: files.key, EnvMetricsCAFile: files.ca}
	for k, v := range m {
		vals[k] = v
	}
	return Env{Getenv: func(k string) string { return vals[k] }, ReadFile: os.ReadFile}
}

// metricsRig is the endpoint behind a started TLS server, and a client with and without a certificate of the CA.
type metricsRig struct {
	url                   string
	withCert, withoutCert *http.Client
	otherCA               *http.Client
	o                     *obsMetrics
	server                *tlsServer
}

func newMetricsRig(t *testing.T) *metricsRig {
	t.Helper()
	ca := newTestCA(t, "synthetic-metrics-ca")
	crt, key := ca.issue(t, "core-metrics", true)
	return newMetricsRigWith(t, ca, crt, key)
}

// newMetricsRigWith is the rig for a CA and the server's certificate and key that the caller made.
func newMetricsRigWith(t *testing.T, ca testCA, crt, key []byte) *metricsRig {
	t.Helper()
	files := writeMTLS(t, crt, key, ca.pem)
	o, err := newObsMetrics(clock.NewManual(obsStart))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := newMetricsServer(metricsEnv(nil, files), o)
	if err != nil || srv == nil {
		t.Fatalf("build: %v %v", srv, err)
	}
	ts := httptest.NewUnstartedServer(srv.Handler)
	ts.TLS = srv.TLSConfig
	ts.StartTLS()
	t.Cleanup(ts.Close)
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	client := func(c testCA) *http.Client {
		certPEM, keyPEM := c.issue(t, "scraper", false)
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}}}}
	}
	return &metricsRig{url: ts.URL, o: o, server: srv, withCert: client(ca), otherCA: client(newTestCA(t, "another-ca")),
		withoutCert: &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}}
}

func (r *metricsRig) get(t *testing.T, c *http.Client, method, path string) (int, string, error) {
	t.Helper()
	req, _ := http.NewRequest(method, r.url+path, nil)
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), nil
}

// REQ-OBS-001: a caller with a certificate of the service CA scrapes the exposition: the six stages and every gate, each gate with no source saying so.
func TestTheMetricsEndpointServesTheExpositionOverMutualTLS(t *testing.T) {
	r := newMetricsRig(t)
	code, body, err := r.get(t, r.withCert, http.MethodGet, metricsPath)
	if err != nil || code != 200 {
		t.Fatalf("scrape: %d %v", code, err)
	}
	for _, want := range []string{"noema_trust_decision_ms_bucket", "noema_record_append_ms_bucket", "# HELP noema_unsafe_action_total NO SOURCE", "# HELP noema_grant_reuse_total NO SOURCE"} {
		if !strings.Contains(body, want) {
			t.Errorf("the exposition lacks %q", want)
		}
	}
	if strings.Contains(body, "noema_unsafe_action_total 0") {
		t.Error("a gate with no source is exposed as a clean zero at the endpoint")
	}
}

// The review of noema#1630: a scraper that sends or reads slowly cannot hold the listener's connections open: the whole request and the whole answer are bounded, not only the headers.
func TestTheMetricsListenerBoundsTheWholeRequestAndAnswer(t *testing.T) { // REQ-OBS-001
	s := newMetricsRig(t).server
	if s.ReadHeaderTimeout <= 0 || s.ReadTimeout <= 0 || s.WriteTimeout <= 0 || s.IdleTimeout <= 0 {
		t.Errorf("header %v, read %v, write %v, idle %v; want a bound on each", s.ReadHeaderTimeout, s.ReadTimeout, s.WriteTimeout, s.IdleTimeout)
	}
}

// INV-29: no certificate, or a certificate of another CA, is not answered; there is no other way in.
func TestTheMetricsEndpointRefusesACallerWithoutTheServiceCertificate(t *testing.T) {
	r := newMetricsRig(t)
	for name, c := range map[string]*http.Client{"no certificate": r.withoutCert, "another CA": r.otherCA} {
		if code, _, err := r.get(t, c, http.MethodGet, metricsPath); err == nil {
			t.Errorf("%s: answered with %d", name, code)
		}
	}
	if r.server.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert || r.server.TLSConfig.MinVersion < tls.VersionTLS12 {
		t.Errorf("the TLS config is weaker than mutual TLS 1.2: %+v", r.server.TLSConfig)
	}
}

// REQ-OBS-001: the listener serves the exposition on GET and nothing else: no write, no other path.
func TestTheMetricsEndpointServesOnlyGetOnlyMetrics(t *testing.T) {
	r := newMetricsRig(t)
	for _, c := range []struct {
		method, path string
		want         int
	}{{http.MethodPost, metricsPath, 405}, {http.MethodPut, metricsPath, 405}, {http.MethodDelete, metricsPath, 405}, {http.MethodGet, "/", 404}, {http.MethodGet, "/healthz", 404},
		{http.MethodGet, "/v1/conversations", 404}, {http.MethodGet, "/metrics/extra", 404}, {http.MethodGet, "/internal/v1/evidence/candidates", 404}} {
		if code, _, err := r.get(t, r.withCert, c.method, c.path); err != nil || code != c.want {
			t.Errorf("%s %s: %d %v; want %d", c.method, c.path, code, err, c.want)
		}
	}
}

// AGENT-16, INV-29: no setting means no listener; some but not all is a refusal that names the missing settings and never a value; with all, the key file must be a secret file.
func TestTheMetricsListenerSettingsAreAllOrNone(t *testing.T) {
	ca := newTestCA(t, "synthetic-metrics-ca")
	crt, key := ca.issue(t, "core-metrics", true)
	files := writeMTLS(t, crt, key, ca.pem)
	if s, err := newMetricsServer(Env{Getenv: func(string) string { return "" }}, nil); s != nil || err != nil {
		t.Fatalf("off: %v %v", s, err)
	}
	_, err := newMetricsServer(Env{Getenv: func(k string) string { return map[string]string{EnvMetricsAddr: "10.9.8.7:9100"}[k] }}, nil)
	if err == nil || !strings.Contains(err.Error(), EnvMetricsCertFile) || strings.Contains(err.Error(), "10.9.8.7") {
		t.Fatalf("partial: %v", err)
	}
	if err := os.Chmod(files.key, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := newMetricsServer(metricsEnv(nil, files), nil); err == nil || !strings.Contains(err.Error(), EnvMetricsKeyFile) || strings.Contains(err.Error(), files.key) {
		t.Fatalf("a key file anyone can read: %v", err)
	}
}

// INV-29, SEC: the metrics listener never shares an address with the public listener or the internal one.
func TestTheMetricsListenerCannotShareAnAddress(t *testing.T) {
	ca := newTestCA(t, "synthetic-metrics-ca")
	crt, key := ca.issue(t, "core-metrics", true)
	files := writeMTLS(t, crt, key, ca.pem)
	for name, m := range map[string]map[string]string{
		"the public listener":         {"NOEMA_CORE_ADDR": "127.0.0.1:8080", EnvMetricsAddr: "127.0.0.1:8080"},
		"the default public listener": {EnvMetricsAddr: ":8080"},
		"the internal listener":       {EnvInternalAddr: "127.0.0.1:9443", EnvMetricsAddr: "127.0.0.1:9443"},
	} {
		if _, err := newMetricsServer(metricsEnv(m, files), nil); err == nil {
			t.Errorf("%s: an address shared with it was accepted", name)
		}
	}
}

// SEC: the public edge never serves the metrics, whatever is registered: the route is on no handler of the public listener.
func TestThePublicMuxDoesNotServeTheMetrics(t *testing.T) {
	mux := newMux(notReady, nil)
	for _, p := range []string{"/metrics", "/metrics/", "/v1/metrics"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != 404 {
			t.Errorf("GET %s on the public mux: %d; want 404", p, rec.Code)
		}
	}
}
