package main

// The facade's own listener is mutual TLS (BEN-39 M2; SR's condition (1) on noema#1595: the agent's token and signature crossed the inbound hop unencrypted; the
// Architect's ruling of 22 Dec 2026 under A1743: "mTLS on the facade hop"; PERD §36.1, AGENTS §6: mTLS between the services, never a shared bearer token). The
// listener serves TLS 1.2 or later only, with its own certificate (NOEMA_MCP_LISTEN_TLS_CERT_FILE, NOEMA_MCP_LISTEN_TLS_KEY_FILE), and requires and verifies a client
// certificate of the configured CA (NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE). Each setting is required and has no default; there is no plain-HTTP mode and no flag
// allows one. Every certificate and key here is made at run time in a temporary directory and is SYNTHETIC; none is committed.

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// countingHandler counts the requests that reach the facade's handler.
type countingHandler struct{ n atomic.Int64 }

func (h *countingHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	h.n.Add(1)
	w.WriteHeader(http.StatusOK)
}

// listenEnv is validEnv with the three listener settings naming p's files.
func listenEnv(p *testPKI) map[string]string {
	env := validEnv()
	env["NOEMA_MCP_LISTEN_TLS_CERT_FILE"] = p.serverCertFile
	env["NOEMA_MCP_LISTEN_TLS_KEY_FILE"] = p.serverKeyFile
	env["NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE"] = p.ca
	return env
}

// startListener serves h on a loopback socket as run serves the facade, with the listener settings of env, and returns host:port.
func startListener(t *testing.T, env map[string]string, h http.Handler) string {
	t.Helper()
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(s, h)
	go func() { _ = serve(srv, ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

func tlsClient(cfg *tls.Config) *http.Client {
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}}
}

// SR condition 1: only an agent with a certificate of the configured CA reaches the handler. Plain HTTP, TLS with no client certificate and a client certificate of
// another CA never do.
func TestTheFacadeListenerIsMutualTLSOnly(t *testing.T) {
	p := makePKI(t.TempDir())
	h := &countingHandler{}
	addr := startListener(t, listenEnv(p), h)

	// (a) Plain HTTP: the agent's token would cross in clear. It never reaches the handler.
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Post("http://"+addr+"/", "application/json", strings.NewReader(`{}`))
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatalf("a plain-HTTP request was served")
		}
	}
	if h.n.Load() != 0 {
		t.Fatalf("a plain-HTTP request reached the handler")
	}

	// (b) TLS with no client certificate, and (c) a client certificate of another CA, sent whatever CAs the facade names (Go's client would otherwise send none):
	// refused in the handshake.
	other := func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &p.otherClient, nil }
	for name, cfg := range map[string]*tls.Config{"no client certificate": {RootCAs: p.pool}, "a client certificate of another CA": {RootCAs: p.pool, GetClientCertificate: other}} {
		resp, err := tlsClient(cfg).Post("https://"+addr+"/", "application/json", strings.NewReader(`{}`))
		if err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s: the connection was accepted (HTTP %d)", name, resp.StatusCode)
		}
		if h.n.Load() != 0 {
			t.Fatalf("%s: a request reached the handler", name)
		}
	}

	// (d) A client certificate of the configured CA, and the facade's certificate checked against that CA: the request reaches the handler.
	resp, err = tlsClient(&tls.Config{RootCAs: p.pool, Certificates: []tls.Certificate{p.client}}).Post("https://"+addr+"/", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("an agent with a certificate of the configured CA was refused: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || h.n.Load() != 1 {
		t.Fatalf("want the request served once, got HTTP %d and %d requests", resp.StatusCode, h.n.Load())
	}
}

// The floor is the core's mTLS listeners' (cmd/core internal_listener.go): a client that offers only TLS 1.1 or lower is refused.
func TestTheFacadeListenerRefusesAnOldTLSVersion(t *testing.T) {
	p := makePKI(t.TempDir())
	h := &countingHandler{}
	addr := startListener(t, listenEnv(p), h)
	cfg := &tls.Config{RootCAs: p.pool, Certificates: []tls.Certificate{p.client}, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}
	if resp, err := tlsClient(cfg).Post("https://"+addr+"/", "application/json", strings.NewReader(`{}`)); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("a TLS 1.1 client was served")
	}
	if h.n.Load() != 0 {
		t.Fatalf("a TLS 1.1 client reached the handler")
	}
}

// (e) Each of the three listener settings is required, with no default and no plain-HTTP fallback; its absence is named, and an unreadable file, a key that is not
// the certificate's and a CA file with no certificate are refused at start, naming the setting and never its value.
func TestTheFacadeListenerSettingsAreRequired(t *testing.T) {
	p := makePKI(t.TempDir())
	names := []string{"NOEMA_MCP_LISTEN_TLS_CERT_FILE", "NOEMA_MCP_LISTEN_TLS_KEY_FILE", "NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE"}
	for _, name := range names {
		env := listenEnv(p)
		delete(env, name)
		if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("missing %s: want an error naming it as missing, got %v", name, err)
		}
		env = listenEnv(p)
		env[name] = filepath.Join(t.TempDir(), "SECRETVALUE-absent.pem")
		if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "SECRETVALUE") {
			t.Fatalf("an unreadable %s: want an error naming the setting and not its value, got %v", name, err)
		}
	}
	env := listenEnv(p)
	env["NOEMA_MCP_LISTEN_TLS_KEY_FILE"] = p.keyFile // the client's key: not the server certificate's
	if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), "NOEMA_MCP_LISTEN_TLS_KEY_FILE") {
		t.Fatalf("a listener certificate with a key that is not its own: want an error naming the setting, got %v", err)
	}
	env = listenEnv(p)
	env["NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE"] = p.serverKeyFile
	if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), "NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE") {
		t.Fatalf("a client CA file with no certificate: want an error naming it, got %v", err)
	}
}

// The built server carries the mutual TLS config: a client certificate required and verified against the client CA, TLS 1.2 or later.
func TestTheFacadeServerRequiresAndVerifiesAClientCertificate(t *testing.T) {
	s, err := loadSettings(getenvOf(validEnv()))
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(s, http.NotFoundHandler())
	if srv.TLSConfig == nil || srv.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert || srv.TLSConfig.ClientCAs == nil || srv.TLSConfig.MinVersion != tls.VersionTLS12 ||
		len(srv.TLSConfig.Certificates) != 1 {
		t.Fatalf("the facade's server is not mutual TLS: %+v", srv.TLSConfig)
	}
}
