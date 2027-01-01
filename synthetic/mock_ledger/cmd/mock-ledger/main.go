// Command mock-ledger serves mock_ledger, a Vellum Bank component (REQ-ENV-009): SYNTHETIC, outside the core, with its own PostgreSQL
// database and its own read, write and bench credentials, each read from a file (AGENTS section 10). The runtime listener
// carries the Action Connector routes; the bench listener carries the benchmark's truth view and fault controls (A960), and nothing else.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	bind "github.com/Noemai-org/noema/synthetic/mock_ledger/internal/listen"
	"github.com/Noemai-org/noema/synthetic/mock_ledger/internal/server"
	"github.com/Noemai-org/noema/synthetic/mock_ledger/internal/store"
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
	read, err := secret(os.Getenv("MOCK_LEDGER_READ_CREDENTIAL_FILE"))
	if err != nil {
		fatal("read credential", err)
	}
	write, err := secret(os.Getenv("MOCK_LEDGER_WRITE_CREDENTIAL_FILE"))
	if err != nil {
		fatal("write credential", err)
	}
	bench, err := secret(os.Getenv("MOCK_LEDGER_BENCH_CREDENTIAL_FILE"))
	if err != nil {
		fatal("bench credential", err)
	}
	if read == write || read == bench || write == bench {
		fatal("credentials", fmt.Errorf("the read, write and bench credentials must all differ"))
	}
	dsn, err := secret(os.Getenv("MOCK_LEDGER_DSN_FILE"))
	if err != nil {
		fatal("database url", err)
	}
	tenant := os.Getenv("MOCK_LEDGER_TENANT_ID") // this reference build serves exactly one tenant; no default (AGENT-16)
	if !server.ValidTenant(tenant) {
		fatal("tenant", fmt.Errorf("MOCK_LEDGER_TENANT_ID must be a tenant id (ten_...)"))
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
		if err := listen("", server.NewTruth(st, bench)).Serve(truth); err != nil {
			fatal("bench listener", err)
		}
	}()
	runtime, err := net.Listen("tcp", env("MOCK_LEDGER_ADDR", ":8096"))
	if err != nil {
		fatal("runtime listener", err)
	}
	// The addresses are the ones bound, not the ones asked for: a harness asks for port 0 and reads them here, so no port is chosen before a process holds it (noema#525).
	slog.Info("mock_ledger (SYNTHETIC) listening", "runtime", runtime.Addr().String(), "bench", truth.Addr().String())
	if err := listen("", server.New(st, read, write, tenant)).Serve(runtime); err != nil {
		fatal("serve", err)
	}
}
