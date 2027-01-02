// Command core is the Noema core service: Trust, Execution, Outcome, the Record, the Evidence
// Layer, the enterprise adapters and the Temporal workers (SoT §35.6).
//
// It serves the two health endpoints and, when the session settings are present, the protected /v1 API (EDG-01 slice 3c). It holds no product logic (PLT-01): the
// composition root is compose.go.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const (
	defaultAddr     = ":8080"
	shutdownTimeout = 10 * time.Second
	headerTimeout   = 5 * time.Second
	probeTimeout    = 2 * time.Second
)

// readiness reports whether every dependency the core needs is available. The skeleton has no
// dependencies wired yet, so it is never ready: /readyz answers 503 until a later task adds them.
type readiness func() (ready bool, reason string)

func notReady() (bool, string) {
	return false, "dependencies are not configured"
}

// newMux returns the health routes and, when api is not nil, the protected /v1 API. /healthz says the process is alive; /readyz says it can serve. The health routes
// are public and outside /v1; everything under /v1/ goes through api (the verified session first), never around it.
func newMux(check readiness, api http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	if api != nil {
		mux.Handle("/v1/", api)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		ready, reason := check()
		w.Header().Set("Content-Type", "application/json")
		if ready {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ready"}` + "\n"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"not_ready","reason":"` + reason + `"}` + "\n"))
	})
	return mux
}

// probeHealth asks a running core for /healthz. The image has no shell or curl, so the container
// health check runs the binary itself with -healthcheck.
func probeHealth(addr string) error {
	host := addr
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	client := &http.Client{Timeout: probeTimeout}
	resp, err := client.Get("http://" + host + "/healthz")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // the status is all that is read; a failed close of an unread body is not actionable
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %d", resp.StatusCode)
	}
	return nil
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz of a running core and exit")
	flag.Parse()
	addr := os.Getenv("NOEMA_CORE_ADDR")
	if addr == "" {
		addr = defaultAddr
	}
	if *healthcheck {
		if err := probeHealth(addr); err != nil {
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The components other tasks build are plugged in by newProcess (compose.go) as their constructors land (/readyz names every one that is still missing).
	env := Env{Getenv: os.Getenv, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	clk := clock.System{}
	gen := ids.New(clk, nil)
	p, err := newProcess(ctx, env, clk, gen, os.Stdout, liveDeps())
	logger := p.Logger // the redacting logger every component received
	if err != nil {
		logger.Error("configuration", "error", err.Error()) // names the setting, the adapter or the tenant, never a value
		p.Close()
		os.Exit(1)
	}
	defer p.Close()
	if p.Handler, err = mountSandbox(env, clk, p.Handler); err != nil { // SBX-04: the sandbox routes, only when every sandbox setting is given
		logger.Error("configuration", "error", err.Error())
		p.Close()
		os.Exit(1)
	}
	srv := p.server(addr)
	internal, err := newInternalServer(env, p.Components.EvidenceRead)
	if err != nil {
		logger.Error("configuration", "error", err.Error())
		p.Close()
		os.Exit(1)
	}
	hop, err := newFacadeHopServer(env, p.API, p.Components, gen) // the facade's mTLS hop to the agent routes (A1743)
	if err != nil {
		logger.Error("configuration", "error", err.Error())
		p.Close()
		os.Exit(1)
	}
	internalFatal := make(chan error, 1)
	if internal != nil {
		go func() {
			if err := internal.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				internalFatal <- errors.New("the internal listener stopped")
			}
		}()
		defer func() {
			sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
			defer cancel()
			_ = internal.Shutdown(sctx)
		}()
		logger.Info("internal listener", "addr", internal.Addr)
	}
	hopFatal, stopHop := startFacadeHop(ctx, hop, logger)
	defer stopHop()

	metrics, err := newMetricsServer(env, p.Obs) // OBS-06: the gate and stage metrics on a listener of their own, over mutual TLS; off without its four settings
	if err != nil {
		logger.Error("configuration", "error", err.Error())
		p.Close()
		os.Exit(1)
	}
	metricsFatal := make(chan error, 1)
	if metrics != nil {
		go func() {
			if err := metrics.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				metricsFatal <- errors.New("the metrics listener stopped")
			}
		}()
		defer func() {
			sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
			defer cancel()
			_ = metrics.Shutdown(sctx)
		}()
		logger.Info("metrics listener", "addr", metrics.Addr)
	}

	logger.Info("core listening", "addr", addr)
	// A worker or a recovery pass that dies on its own stops the server and the exit is non-zero, so Compose restarts the process (A442).
	// A2278: on a stop signal the worker takes no new work at once and drains, alongside the server, within the same existing shutdownTimeout.
	code := serveAndDrain(ctx, srv, mergeFatal(ctx, append(p.fatalChans(), internalFatal, hopFatal, metricsFatal)...), p.Worker, shutdownTimeout, logger)
	p.Close()
	if code != 0 {
		os.Exit(code)
	}
}
