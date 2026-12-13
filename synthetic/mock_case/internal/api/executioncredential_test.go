package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Noemai-org/noema/synthetic/mock_case/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/config"
)

// A1223 (TEN-01, REQ-ENV-002): the core's execution credential reads the case API and makes the three case writes its connector makes, create a case, route it and append evidence (A1254). Every other write,
// the truth and control API (which holds the fault endpoints and the oracle) and any tenant-scoped mode are refused. SYNTHETIC tokens (AGENT-25).
func TestTheExecutionCredentialReadsAndMakesTheTwoCaseWritesAndNothingElse(t *testing.T) {
	const run, bench, read, exec = "runtime-token-runtime-token-runtime-token", "bench-token-bench-token-bench-token-xx", "read-token-read-token-read-token-read-token", "exec-token-exec-token-exec-token-exec-token"
	status := func(cfg *config.Config, want auth.Identity, method, path, token string) int {
		s := New(cfg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
		h := s.gate(want, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "test")
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	cfg := &config.Config{RuntimeToken: run, BenchToken: bench, ReadToken: read, ExecutionToken: exec}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/v1/cases"}, {http.MethodGet, "/v1/cases/case_1"}, {http.MethodGet, "/v1/complaints"},
		{http.MethodPost, "/v1/cases"}, {http.MethodPost, "/v1/cases/case_1/route"}, {http.MethodPost, "/v1/cases/case_1/evidence"}, // A1254 B2: evidence too
	} {
		if got := status(cfg, auth.Runtime, c.method, c.path, exec); got != http.StatusNoContent {
			t.Errorf("%s %s with the execution credential = %d, want it served", c.method, c.path, got)
		}
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/v1/cases/case_1/complaints"}, {http.MethodPost, "/v1/cases/case_1/evidence/x"}, {http.MethodPost, "/v1/cases//evidence"}, {http.MethodPut, "/v1/cases/case_1/evidence"}, {http.MethodPost, "/v1/cases/case_1/route/x"},
		{http.MethodPost, "/v1/cases//route"}, {http.MethodPost, "/v1/cases/case_1"}, {http.MethodPost, "/v1/complaints"},
		{http.MethodPut, "/v1/cases"}, {http.MethodPatch, "/v1/cases/case_1"}, {http.MethodDelete, "/v1/cases/case_1"}, {http.MethodPut, "/v1/cases/case_1/route"},
	} {
		if got := status(cfg, auth.Runtime, c.method, c.path, exec); got != http.StatusForbidden {
			t.Errorf("%s %s with the execution credential = %d, want 403", c.method, c.path, got)
		}
	}
	for _, path := range []string{"/v1/bench/truth", "/v1/faults", "/v1/admin/reset"} { // the truth and control API: the execution credential is not the bench credential
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if got := status(cfg, auth.Bench, method, path, exec); got != http.StatusForbidden {
				t.Errorf("%s %s (bench API) with the execution credential = %d, want 403", method, path, got)
			}
		}
	}
	if got := status(cfg, auth.Runtime, http.MethodPost, "/v1/cases", read); got != http.StatusForbidden {
		t.Errorf("the read credential makes a write = %d, want 403: the execution credential is a different one", got)
	}
	scoped := &config.Config{RuntimeToken: run, BenchToken: bench, ExecutionToken: exec, TenantTokens: map[string]string{"ten_alpha": "tenant-token-tenant-token-tenant-token-x"}}
	if got := status(scoped, auth.Runtime, http.MethodPost, "/v1/cases", exec); got == http.StatusNoContent {
		t.Errorf("with per-tenant credentials the execution credential was served: it names no tenant")
	}
	none := &config.Config{RuntimeToken: run, BenchToken: bench}
	if got := status(none, auth.Runtime, http.MethodPost, "/v1/cases", exec); got != http.StatusUnauthorized {
		t.Errorf("with no execution credential configured = %d, want 401", got)
	}
}
