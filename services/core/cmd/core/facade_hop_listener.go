package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// The facade hop listener is the core's side of the MCP facade's hop (BEN-39 M2; the Architect's ruling A1743, PERD §36.1: mTLS between the services, never a shared
// bearer token). It serves the two agent routes only (A1679: the same handlers the public edge mounts for them), over mutual TLS: a caller without a certificate from
// the hop's CA never reaches a handler. Its settings have no default; with none of them given it is off (the facade then reaches no core, which is fail-closed), with
// some of them given the process refuses to start, as the internal listener's (A1244). Its header timeout is the public listener's; no number here is its own.
const (
	EnvFacadeHopAddr     = "NOEMA_FACADE_HOP_ADDR"
	EnvFacadeHopCertFile = "NOEMA_FACADE_HOP_TLS_CERT_FILE"
	EnvFacadeHopKeyFile  = "NOEMA_FACADE_HOP_TLS_KEY_FILE"
	EnvFacadeHopCAFile   = "NOEMA_FACADE_HOP_TLS_CA_FILE"
)

// newFacadeHopServer builds the hop's server, or none when it is not configured. api is the public /v1 handler: the agent routes exist only where the edge does
// (A1679), so a configured hop over a core with no edge is an error.
func newFacadeHopServer(env Env, api http.Handler, c Components, ids session.IDs) (*tlsServer, error) {
	cfg, on, err := listenerSettings(env, "facade hop listener", [4]string{EnvFacadeHopAddr, EnvFacadeHopCertFile, EnvFacadeHopKeyFile, EnvFacadeHopCAFile})
	if err != nil || !on {
		return nil, err
	}
	if api == nil {
		return nil, errors.New("facade hop listener: the edge is not configured, so the agent routes are not mounted")
	}
	tc, err := cfg.tlsConfig(env)
	if err != nil {
		return nil, err
	}
	return &tlsServer{&http.Server{Addr: cfg.addr, Handler: facadeHopHandler(c, ids), TLSConfig: tc, ReadHeaderTimeout: headerTimeout}}, nil
}

// facadeHopHandler mounts the agent routes and nothing else: every other path is 404 (no health route, no human route).
func facadeHopHandler(c Components, ids session.IDs) http.Handler {
	mux := http.NewServeMux()
	for _, r := range proposalRoutes(c, ids) {
		if r.Agent {
			mux.Handle(r.Pattern, r.Handler)
		}
	}
	return mux
}

// startFacadeHop runs the hop as main runs the internal listener: its unexpected stop is fatal, and the returned stop shuts it down gracefully. With no hop it
// returns a channel that never fires and a stop that does nothing.
func startFacadeHop(ctx context.Context, hop *tlsServer, logger *slog.Logger) (<-chan error, func()) {
	fatal := make(chan error, 1)
	if hop == nil {
		return fatal, func() {}
	}
	go func() {
		if err := hop.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatal <- errors.New("the facade hop listener stopped")
		}
	}()
	logger.Info("facade hop listener", "addr", hop.Addr)
	return fatal, func() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		_ = hop.Shutdown(sctx)
	}
}
