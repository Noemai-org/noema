// Command reference-target serves the Noema reference target (REQ-ENV-009): SYNTHETIC, outside the core, with its own read and
// write credentials, each read from a file (AGENTS section 10). The seed records are synthetic and fixed.
package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/reference_target/internal/server"
	"github.com/Noemai-org/noema/synthetic/reference_target/internal/store"
)

// syntheticClock starts at a fixed instant and advances one second per reading: a labelled SYNTHETIC clock, never the wall clock.
type syntheticClock struct{ t time.Time }

func (c *syntheticClock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

func secret(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return v, nil
}

func main() {
	addr, readFile, writeFile := os.Getenv("REFERENCE_TARGET_ADDR"), os.Getenv("REFERENCE_TARGET_READ_CREDENTIAL_FILE"), os.Getenv("REFERENCE_TARGET_WRITE_CREDENTIAL_FILE")
	if addr == "" {
		addr = ":8095"
	}
	read, err := secret(readFile)
	if err != nil {
		slog.Error("read credential", "error", err.Error())
		os.Exit(1)
	}
	write, err := secret(writeFile)
	if err != nil {
		slog.Error("write credential", "error", err.Error())
		os.Exit(1)
	}
	if read == write {
		slog.Error("the read and write credentials must differ")
		os.Exit(1)
	}
	seed := map[string]map[string]any{
		"R-1001": {"status": "OPEN", "label": "SYNTHETIC record one"},
		"R-1002": {"status": "OPEN", "label": "SYNTHETIC record two"},
		"R-1003": {"status": "OPEN", "label": "SYNTHETIC record three"},
	}
	st := store.New(&syntheticClock{t: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}, seed)
	srv := &http.Server{Addr: addr, Handler: server.New(st, read, write), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	slog.Info("reference target (SYNTHETIC) listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("serve", "error", err.Error())
		os.Exit(1)
	}
}
