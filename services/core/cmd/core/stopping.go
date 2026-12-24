package main

import (
	"context"
	"net/http"
	"sync/atomic"
)

// stopping.go: how /readyz speaks while the process stops (EXE-19; A1979; REQ-OPS-003, INV-16). Shutdown begins at the signal (the end of the process's context), when the server is told
// to stop after a fatal error, or when the process is closed, whichever comes first. From then on /readyz refuses, before anything is drained, and never goes back. /healthz is not touched.

// reasonStopping is what /readyz says while the process stops. It is fixed text; the parts being closed are not asked.
const reasonStopping = "stopping"

// stopState is whether the process has begun to stop. It is set once and never cleared.
type stopState struct{ begun atomic.Bool }

func (s *stopState) begin() { s.begun.Store(true) }

// readiness is inner until the process begins to stop, by begin or by the end of ctx. It looks again after inner has answered, so a check that was running when the stop began does not
// report ready.
func (s *stopState) readiness(ctx context.Context, inner readiness) readiness {
	stopping := func() bool { return s.begun.Load() || ctx.Err() != nil }
	return func() (bool, string) {
		if stopping() {
			return false, reasonStopping
		}
		ok, reason := inner()
		if stopping() {
			return false, reasonStopping
		}
		return ok, reason
	}
}

// server is the process's public server on addr. Once it is told to stop, /readyz refuses.
func (p *Process) server(addr string) httpServer {
	return p.stopFirst(&http.Server{Addr: addr, Handler: p.Handler, ReadHeaderTimeout: headerTimeout})
}

// stopFirst is srv with a Shutdown that begins the process's stop before the server stops: a worker that died or a listener that failed sends no signal.
func (p *Process) stopFirst(srv httpServer) httpServer { return stopFirstServer{srv, p.stopping.begin} }

type stopFirstServer struct {
	httpServer
	begin func()
}

func (s stopFirstServer) Shutdown(ctx context.Context) error {
	s.begin()
	return s.httpServer.Shutdown(ctx)
}
