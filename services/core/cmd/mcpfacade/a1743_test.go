package main

// A1743 (BEN-39 M2; PERD §36.1, AGENTS §6: mTLS between the services, never a shared bearer token): the facade-to-core hop is mutual TLS. The facade presents its
// own client certificate (NOEMA_MCP_TLS_CERT_FILE and NOEMA_MCP_TLS_KEY_FILE) and trusts only the configured CA for the core (NOEMA_MCP_TLS_CA_FILE); each setting
// is required and has no default. A hop that accepts a connection without a client certificate is refused: the core never asked for one, so nothing is sent.
// Every certificate and key here is made at run time for the test, in a temporary directory, and is SYNTHETIC; none is committed.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testPKI is one SYNTHETIC CA with a server certificate for 127.0.0.1 and a client certificate, the client's files written under dir.
type testPKI struct {
	pool                  *x509.CertPool
	server, client        tls.Certificate
	certFile, keyFile, ca string
	// serverCertFile and serverKeyFile are the facade's own listener's certificate and key (SR condition 1 on noema#1595, A1743): the server certificate above.
	serverCertFile, serverKeyFile string
	otherCA                       *x509.CertPool
	otherServer, otherClient      tls.Certificate
}

func newKey() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

// issue signs a leaf for usage under ca (self-signed when ca is nil) and returns it with its DER bytes.
func issue(serial int64, ca *x509.Certificate, caKey *ecdsa.PrivateKey, isCA bool, usage x509.ExtKeyUsage) (tls.Certificate, *x509.Certificate) {
	key := newKey()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "SYNTHETIC test " + big.NewInt(serial).String()},
		NotBefore: time.Unix(0, 0), NotAfter: time.Unix(1<<33, 0), BasicConstraintsValid: true, IsCA: isCA}
	if isCA {
		tmpl.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature
	} else {
		tmpl.KeyUsage = x509.KeyUsageDigitalSignature
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		tmpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	parent, signer := tmpl, key
	if ca != nil {
		parent, signer = ca, caKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, signer)
	if err != nil {
		panic(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: cert}, cert
}

func writePEM(path, kind string, der []byte) {
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600); err != nil {
		panic(err)
	}
}

// makePKI writes the client's certificate, key and the CA under dir.
func makePKI(dir string) *testPKI {
	caPair, ca := issue(1, nil, nil, true, 0)
	caKey, _ := caPair.PrivateKey.(*ecdsa.PrivateKey)
	server, _ := issue(2, ca, caKey, false, x509.ExtKeyUsageServerAuth)
	client, _ := issue(3, ca, caKey, false, x509.ExtKeyUsageClientAuth)
	otherPair, other := issue(4, nil, nil, true, 0)
	otherKey, _ := otherPair.PrivateKey.(*ecdsa.PrivateKey)
	otherServer, _ := issue(5, other, otherKey, false, x509.ExtKeyUsageServerAuth)
	otherClient, _ := issue(6, other, otherKey, false, x509.ExtKeyUsageClientAuth)
	p := &testPKI{pool: x509.NewCertPool(), server: server, client: client, otherCA: x509.NewCertPool(), otherServer: otherServer, otherClient: otherClient,
		certFile: filepath.Join(dir, "client.pem"), keyFile: filepath.Join(dir, "client-key.pem"), ca: filepath.Join(dir, "ca.pem"),
		serverCertFile: filepath.Join(dir, "server.pem"), serverKeyFile: filepath.Join(dir, "server-key.pem")}
	p.pool.AddCert(ca)
	p.otherCA.AddCert(other)
	keyDER, err := x509.MarshalPKCS8PrivateKey(client.PrivateKey)
	if err != nil {
		panic(err)
	}
	writePEM(p.certFile, "CERTIFICATE", client.Certificate[0])
	writePEM(p.keyFile, "PRIVATE KEY", keyDER)
	writePEM(p.ca, "CERTIFICATE", ca.Raw)
	serverKeyDER, err := x509.MarshalPKCS8PrivateKey(server.PrivateKey)
	if err != nil {
		panic(err)
	}
	writePEM(p.serverCertFile, "CERTIFICATE", server.Certificate[0])
	writePEM(p.serverKeyFile, "PRIVATE KEY", serverKeyDER)
	return p
}

// sharedPKI is the SYNTHETIC PKI of every other test of the package: validEnv names its files, and mtlsServer serves the core stand-in with its server certificate.
var sharedPKI *testPKI

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mcpfacade-synthetic-pki-")
	if err != nil {
		panic(err)
	}
	sharedPKI = makePKI(dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// mtlsServer serves h as the core's mTLS listener would: sharedPKI's server certificate, a client certificate from its CA required and verified.
func mtlsServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	return coreOver(t, sharedPKI, tls.RequireAndVerifyClientCert, h)
}

// hopEnv is validEnv with the three hop settings naming p's files and the core at url.
func hopEnv(p *testPKI, url string) map[string]string {
	env := validEnv()
	env["NOEMA_MCP_TLS_CERT_FILE"] = p.certFile
	env["NOEMA_MCP_TLS_KEY_FILE"] = p.keyFile
	env["NOEMA_MCP_TLS_CA_FILE"] = p.ca
	env[EnvCoreBaseURL] = url
	return env
}

// coreOver serves core over TLS with p's server certificate, asking for client certificates as auth says and trusting p's CA for them.
func coreOver(t *testing.T, p *testPKI, auth tls.ClientAuthType, core http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(core)
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{p.server}, ClientCAs: p.pool, ClientAuth: auth}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// hopClient is the facade's client of the core as run builds it from s.
func hopClient(s settings) *http.Client { return newClient(s) }

func TestA1743TheHopSettingsAreRequired(t *testing.T) {
	p := makePKI(t.TempDir())
	for _, name := range []string{"NOEMA_MCP_TLS_CERT_FILE", "NOEMA_MCP_TLS_KEY_FILE", "NOEMA_MCP_TLS_CA_FILE"} {
		env := hopEnv(p, "https://127.0.0.1:1")
		delete(env, name)
		if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("missing %s: want an error naming it, got %v", name, err)
		}
		env = hopEnv(p, "https://127.0.0.1:1")
		env[name] = filepath.Join(t.TempDir(), "SECRETVALUE-absent.pem")
		if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "SECRETVALUE") {
			t.Fatalf("an unreadable %s: want an error naming the setting and not its value, got %v", name, err)
		}
	}
	env := hopEnv(p, "https://127.0.0.1:1")
	env["NOEMA_MCP_TLS_KEY_FILE"] = env["NOEMA_MCP_TLS_CA_FILE"]
	if _, err := loadSettings(getenvOf(env)); err == nil {
		t.Fatalf("a certificate with a key that is not its own was accepted")
	}
}

// A1743: the facade reaches a core that requires and verifies a client certificate, with its own; and it refuses a core that accepts a connection without one
// (it never asked): nothing is sent and the state is not known, never success.
func TestA1743TheHopIsMutualTLSOnly(t *testing.T) {
	p := makePKI(t.TempDir())
	core := &stubCore{status: 200, reply: replyAllow}
	srv := coreOver(t, p, tls.RequireAndVerifyClientCert, core)
	s, err := loadSettings(getenvOf(hopEnv(p, srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	tr := result(t, rpc(t, newHandler(s, hopClient(s)), call(proposeTool, oddArgs), creds()))
	if tr.IsError || string(tr.StructuredContent) != replyAllow || core.n() != 1 {
		t.Fatalf("the facade did not reach a core that requires its client certificate (calls %d): %+v", core.n(), tr)
	}
	if got := core.last(t); got.header.Get("Authorization") != testToken {
		t.Fatalf("the call reached the core without the caller's credential")
	}

	for name, auth := range map[string]tls.ClientAuthType{"no client certificate asked": tls.NoClientCert} {
		open := &stubCore{status: 200, reply: replyAllow}
		srv := coreOver(t, p, auth, open)
		s, err := loadSettings(getenvOf(hopEnv(p, srv.URL)))
		if err != nil {
			t.Fatal(err)
		}
		tr := result(t, rpc(t, newHandler(s, hopClient(s)), call(proposeTool, oddArgs), creds()))
		if open.n() != 0 || !tr.IsError || len(tr.StructuredContent) != 0 || len(tr.Content) != 1 || tr.Content[0].Text != unknownState {
			t.Fatalf("%s: the hop accepted a connection without a client certificate (calls %d): %+v", name, open.n(), tr)
		}
	}
}

// A1743, the core's side of the hop as the facade needs it: a client with no certificate, or with one from another CA, is refused before any request is read.
func TestA1743ACoreThatRequiresAClientCertificateRefusesAConnectionWithoutOne(t *testing.T) {
	p := makePKI(t.TempDir())
	core := &stubCore{status: 200, reply: replyAllow}
	srv := coreOver(t, p, tls.RequireAndVerifyClientCert, core)
	for name, certs := range map[string][]tls.Certificate{"no client certificate": nil, "a certificate from another CA": {p.otherClient}} {
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: p.pool, Certificates: certs}}}
		resp, err := c.Post(srv.URL+"/v1/proposals", "application/json", strings.NewReader(oddArgs))
		if err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s: the connection was accepted (HTTP %d)", name, resp.StatusCode)
		}
		if core.n() != 0 {
			t.Fatalf("%s: a request reached the core", name)
		}
	}
}

// A1743: the facade trusts only the configured CA for the core: a core with a certificate from another CA is no reply, even with a client certificate asked for.
func TestA1743ACoreOutsideTheConfiguredCAIsNoReply(t *testing.T) {
	p := makePKI(t.TempDir())
	core := &stubCore{status: 200, reply: replyAllow}
	srv := httptest.NewUnstartedServer(core)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{p.otherServer}, ClientCAs: p.pool, ClientAuth: tls.RequireAndVerifyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	s, err := loadSettings(getenvOf(hopEnv(p, srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	tr := result(t, rpc(t, newHandler(s, hopClient(s)), call(proposeTool, oddArgs), creds()))
	if !tr.IsError || core.n() != 0 {
		t.Fatalf("a core outside the configured CA was read (calls %d): %+v", core.n(), tr)
	}
}

// A1743, the hop's floor and its CA file (hand mutants of this pass): a core that offers only a TLS version below the floor of the core's own mTLS listener
// (TLS 1.2, cmd/core internal_listener.go) is refused before anything is sent, and a CA file that holds no certificate is refused at start.
func TestA1743TheHopRefusesAnOldTLSVersionAndAnEmptyCAFile(t *testing.T) {
	p := makePKI(t.TempDir())
	core := &stubCore{status: 200, reply: replyAllow}
	srv := httptest.NewUnstartedServer(core)
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11, Certificates: []tls.Certificate{p.server}, ClientCAs: p.pool,
		ClientAuth: tls.RequireAndVerifyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	s, err := loadSettings(getenvOf(hopEnv(p, srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	if tr := result(t, rpc(t, newHandler(s, hopClient(s)), call(proposeTool, oddArgs), creds())); !tr.IsError || core.n() != 0 {
		t.Fatalf("a core below TLS 1.2 was read (calls %d): %+v", core.n(), tr)
	}
	env := hopEnv(p, "https://127.0.0.1:1")
	env["NOEMA_MCP_TLS_CA_FILE"] = env["NOEMA_MCP_TLS_KEY_FILE"]
	if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), "NOEMA_MCP_TLS_CA_FILE") {
		t.Fatalf("a CA file with no certificate: want an error naming it, got %v", err)
	}
}
