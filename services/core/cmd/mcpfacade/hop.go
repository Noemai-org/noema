package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
)

// The facade-to-core hop is mutual TLS (A1743; PERD §36.1, AGENTS §6: mTLS between the services, never a shared bearer token). The facade presents its own client
// certificate and trusts only the configured CA for the core. Each file setting is required and has no default; an error names the setting, never its value.
const (
	// EnvTLSCertFile and EnvTLSKeyFile are the facade's client certificate and its key (PEM).
	EnvTLSCertFile = "NOEMA_MCP_TLS_CERT_FILE"
	EnvTLSKeyFile  = "NOEMA_MCP_TLS_KEY_FILE"
	// EnvTLSCAFile is the CA (PEM) the core's server certificate must chain to; the system's roots are not used.
	EnvTLSCAFile = "NOEMA_MCP_TLS_CA_FILE"
)

// errHopNotMutual is a core that completed the handshake without asking for the facade's client certificate: it would accept a connection without one, so it is
// not the core's mTLS listener and nothing is sent to it.
var errHopNotMutual = errors.New("mcpfacade: the core did not ask for a client certificate")

// hopTLS is the facade's side of the hop: its own certificate and the CA trusted for the core.
type hopTLS struct {
	cert  tls.Certificate
	roots *x509.CertPool
}

// loadHop reads the three files. A file that cannot be read, a certificate whose key is not its own and a CA file that holds no certificate are each refused.
func loadHop(getenv func(string) string) (hopTLS, error) {
	read := func(name string) ([]byte, error) {
		b, err := os.ReadFile(getenv(name))
		if err != nil {
			return nil, fmt.Errorf("mcpfacade: the file %s names cannot be read", name)
		}
		return b, nil
	}
	certPEM, err := read(EnvTLSCertFile)
	if err != nil {
		return hopTLS{}, err
	}
	keyPEM, err := read(EnvTLSKeyFile)
	if err != nil {
		return hopTLS{}, err
	}
	caPEM, err := read(EnvTLSCAFile)
	if err != nil {
		return hopTLS{}, err
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return hopTLS{}, fmt.Errorf("mcpfacade: %s and %s are not a certificate and its key", EnvTLSCertFile, EnvTLSKeyFile)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return hopTLS{}, fmt.Errorf("mcpfacade: %s holds no certificate", EnvTLSCAFile)
	}
	return hopTLS{cert: pair, roots: roots}, nil
}

// dialTLS opens one connection to the core: TCP under the dialer's bound, then a TLS handshake under the call deadline that verifies the core's certificate against
// the configured CA and the origin's host, and presents the facade's certificate when the core asks for it. A core that did not ask is refused (errHopNotMutual).
// The version floor is the core's own mTLS listener's (cmd/core internal_listener.go).
func (s settings) dialTLS(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	raw, err := dialerOf(s).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	asked := false
	conn := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: s.hop.roots, ServerName: host, NextProtos: []string{"h2", "http/1.1"},
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			asked = true
			return &s.hop.cert, nil
		}})
	hctx, cancel := context.WithTimeout(ctx, s.callTimeout)
	defer cancel()
	if err := conn.HandshakeContext(hctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	if !asked {
		_ = conn.Close()
		return nil, errHopNotMutual
	}
	return conn, nil
}
