package main

import (
	"crypto/tls"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// The facade hop listener: the core side of the MCP facade's hop (BEN-39 M2; the Architect's ruling A1743, PERD §36.1).
const (
	EnvFacadeHopAddr     = "NOEMA_FACADE_HOP_ADDR"
	EnvFacadeHopCertFile = "NOEMA_FACADE_HOP_TLS_CERT_FILE"
	EnvFacadeHopKeyFile  = "NOEMA_FACADE_HOP_TLS_KEY_FILE"
	EnvFacadeHopCAFile   = "NOEMA_FACADE_HOP_TLS_CA_FILE"
)

// newFacadeHopServer is a red-commit stub: server TLS only, the whole API.
func newFacadeHopServer(env Env, api http.Handler, _ Components, _ session.IDs) (*tlsServer, error) {
	if env.Getenv(EnvFacadeHopAddr) == "" {
		return nil, nil
	}
	certPEM, _ := env.ReadFile(env.Getenv(EnvFacadeHopCertFile))
	keyPEM, _ := env.ReadFile(env.Getenv(EnvFacadeHopKeyFile))
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, errors.New("stub")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	return &tlsServer{&http.Server{Addr: env.Getenv(EnvFacadeHopAddr), Handler: api, TLSConfig: cfg, ReadHeaderTimeout: headerTimeout}}, nil
}
