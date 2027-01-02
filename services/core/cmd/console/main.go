// Command console is the operator console's backend (UI-08 slice 1; REQ-UI-003, REQ-SEC-001, REQ-SEC-004; INV-03, INV-12, INV-25; A1901, A1905, A2022, A2028). It is a process of the core's
// image, beside cmd/ops, and serves one tenant. The composition is console/app; this file only starts it. It holds no signing key, writes nothing itself and reaches no connector
// (boundary_test.go, and the database matrix of platform/db/console_read_test.go).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Noemai-org/noema/services/core/console/app"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, err := app.Build(ctx, os.Getenv, clock.System{}, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "console:", err)
		os.Exit(1)
	}
	defer a.Close()
	if err := a.Serve(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "console:", err)
		os.Exit(1)
	}
}
