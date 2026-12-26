package main

import (
	"context"
	"log/slog"
	"time"
)

// serveAndDrain serves srv until a stop signal or a fatal error, and on a signal drains the worker alongside the server, within the same bound (A2278). main serves through it
// alone, so the drain cannot be left out of the process (SR2 on #1901).
func serveAndDrain(ctx context.Context, srv httpServer, fatal <-chan error, rw *RunningWorker, bound time.Duration, logger *slog.Logger) int {
	drained := drainOnStop(ctx, rw, bound)
	code := serve(ctx, srv, fatal, bound, logger)
	drained()
	return code
}
