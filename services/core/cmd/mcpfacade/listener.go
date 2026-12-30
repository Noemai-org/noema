package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
)

// The facade's own listener is mutual TLS (SR's condition (1) on noema#1595: the agent's token and signature must not cross the inbound hop unencrypted; the
// Architect's ruling of 22 Dec 2026 under A1743: mTLS on the facade hop; PERD §36.1, AGENTS §6). It serves TLS 1.2 or later only, with its own certificate, and
// requires and verifies a client certificate of the configured CA. Each setting is required and has no default; there is no plain-HTTP mode and no flag allows one.
// An error names the setting, never its value (AGENT-13).
const (
	// EnvListenCertFile and EnvListenKeyFile are the facade listener's server certificate and its key (PEM).
	EnvListenCertFile = "NOEMA_MCP_LISTEN_TLS_CERT_FILE"
	EnvListenKeyFile  = "NOEMA_MCP_LISTEN_TLS_KEY_FILE"
	// EnvListenClientCAFile is the CA (PEM) every client certificate must chain to; the system's roots are not used.
	EnvListenClientCAFile = "NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE"
)

// loadListenTLS reads the three files. A file that cannot be read, a certificate whose key is not its own and a CA file that holds no certificate are each refused.
// The floor and the client authentication are the core's own mTLS listeners' (cmd/core internal_listener.go tlsConfig).
func loadListenTLS(getenv func(string) string) (*tls.Config, error) {
	read := func(name string) ([]byte, error) {
		b, err := os.ReadFile(getenv(name))
		if err != nil {
			return nil, fmt.Errorf("mcpfacade: the file %s names cannot be read", name)
		}
		return b, nil
	}
	certPEM, err := read(EnvListenCertFile)
	if err != nil {
		return nil, err
	}
	keyPEM, err := read(EnvListenKeyFile)
	if err != nil {
		return nil, err
	}
	caPEM, err := read(EnvListenClientCAFile)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("mcpfacade: %s and %s are not a certificate and its key", EnvListenCertFile, EnvListenKeyFile)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("mcpfacade: %s holds no certificate", EnvListenClientCAFile)
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}, nil
}

// serve serves srv on ln over its mutual TLS config only (newServer sets it from the settings). There is no plain-HTTP path.
func serve(srv *http.Server, ln net.Listener) error { return srv.ServeTLS(ln, "", "") }
