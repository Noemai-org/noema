// Command mock-record serves mock_record, the Vellum Communications record service (REQ-ENV-013, A861): SYNTHETIC, outside the core, with its own PostgreSQL database and its own read, write and bench
// credentials, each read from a file. The runtime listener carries the Action Connector routes; the truth listener, on bench_net only, carries the benchmark's view and nothing else.
package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/config"
	"github.com/Noemai-org/noema/synthetic/mock_record/internal/listen"
	"github.com/Noemai-org/noema/synthetic/mock_record/internal/server"
	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
)

func fatal(msg string, err error) {
	slog.Error(msg, "error", err.Error())
	os.Exit(1)
}

func serving(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: server.ReadTimeout, ReadTimeout: server.ReadTimeout, WriteTimeout: server.ReadTimeout + server.RequestDeadline}
}

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fatal("settings", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	st, err := store.Open(ctx, cfg.DSN)
	if err != nil {
		fatal("open", err)
	}
	if err := st.Migrate(ctx); err != nil {
		fatal("migrate", err)
	}
	if err := st.Seed(ctx); err != nil {
		fatal("seed", err)
	}
	faults := server.NewFaults(st)
	var truth net.Listener
	if cfg.BenchBindVia != "" { // as mock_case: beside a host that is on bench_net only (A934, A959)
		truth, err = listen.Via(cfg.BenchBindVia, cfg.BenchPort)
	} else {
		truth, err = listen.Bench(cfg.BenchAddr, cfg.DSN)
	}
	if err != nil {
		fatal("truth listener", err)
	}
	go func() {
		if err := serving("", server.NewTruth(st, cfg.Bench, faults)).Serve(truth); err != nil {
			fatal("truth listener", err)
		}
	}()
	slog.Info("mock_record (SYNTHETIC) listening", "address", cfg.Addr, "truth_address", truth.Addr().String())
	if err := serving(cfg.Addr, server.New(st, cfg.Read, cfg.Write, cfg.TenantID, faults)).ListenAndServe(); err != nil {
		fatal("serve", err)
	}
}
