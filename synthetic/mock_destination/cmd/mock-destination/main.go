// Command mock-destination serves mock_destination, a Vellum Bank payment-rail component (REQ-ENV-012): SYNTHETIC, outside the core, with its own PostgreSQL
// database and its own read and bench credentials, each read from a file (AGENTS section 10). The runtime listener is read-only; the bench
// listener carries the control and the truth view and nothing else.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	bind "github.com/Noemai-org/noema/synthetic/mock_destination/internal/listen"
	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/server"
	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/store"
)

func secret(path string) (string, error) {
	b, err := os.ReadFile(path) // #nosec G703,G304 -- the path is a file the operator names on the command line of a SYNTHETIC test double, never taken from a request
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return v, nil
}

func fatal(msg string, err error) {
	slog.Error(msg, "error", err.Error())
	os.Exit(1)
}

func listen(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
}

func main() {
	env := func(k, d string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return d
	}
	read, err := secret(os.Getenv("MOCK_DESTINATION_READ_CREDENTIAL_FILE"))
	if err != nil {
		fatal("read credential", err)
	}
	bench, err := secret(os.Getenv("MOCK_DESTINATION_BENCH_CREDENTIAL_FILE"))
	if err != nil {
		fatal("bench credential", err)
	}
	if read == bench {
		fatal("credentials", fmt.Errorf("the read and bench credentials must differ"))
	}
	dsn, err := secret(os.Getenv("MOCK_DESTINATION_DSN_FILE"))
	if err != nil {
		fatal("database url", err)
	}
	tenant := os.Getenv("MOCK_DESTINATION_TENANT_ID") // this service serves exactly one tenant; no default (AGENT-16)
	if !server.ValidTenant(tenant) {
		fatal("tenant", fmt.Errorf("MOCK_DESTINATION_TENANT_ID must be a tenant id (ten_...)"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	st, err := store.Open(ctx, dsn)
	if err != nil {
		fatal("open", err)
	}
	if err := st.Migrate(ctx); err != nil {
		fatal("migrate", err)
	}
	if err := st.Seed(ctx); err != nil {
		fatal("seed", err)
	}
	truth, err := bind.Bench(os.Getenv) // bench_net only (A959): no default, the service does not start without a setting
	if err != nil {
		fatal("bench listener", err)
	}
	go func() {
		if err := listen("", server.NewBench(st, bench)).Serve(truth); err != nil {
			fatal("bench listener", err)
		}
	}()
	slog.Info("mock_destination (SYNTHETIC) listening")
	if err := listen(env("MOCK_DESTINATION_ADDR", ":8105"), server.New(st, read, tenant)).ListenAndServe(); err != nil {
		fatal("serve", err)
	}
}
