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

// A1094 (TEN-01, REQ-ENV-002): the core's own read credential reads the case API and does nothing else. It never writes, never opens the truth and control API, and where each
// tenant has its own credential it opens nothing, because it names no tenant.
func TestTheReadCredentialReadsTheCaseAPIAndNothingElse(t *testing.T) {
	const run, bench, read = "runtime-token-runtime-token-runtime-token", "bench-token-bench-token-bench-token-xx", "read-token-read-token-read-token-read-token"
	status := func(cfg *config.Config, want auth.Identity, method, token string) int {
		s := New(cfg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
		h := s.gate(want, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "test")
		r := httptest.NewRequest(method, "/v1/cases", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	cfg := &config.Config{RuntimeToken: run, BenchToken: bench, ReadToken: read}
	if got := status(cfg, auth.Runtime, http.MethodGet, read); got != http.StatusNoContent {
		t.Errorf("a read with the read credential = %d, want it served", got)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if got := status(cfg, auth.Runtime, method, read); got != http.StatusForbidden {
			t.Errorf("%s with the read credential = %d, want 403", method, got)
		}
	}
	if got := status(cfg, auth.Bench, http.MethodGet, read); got != http.StatusForbidden {
		t.Errorf("the truth API with the read credential = %d, want 403", got)
	}
	scoped := &config.Config{RuntimeToken: run, BenchToken: bench, ReadToken: read, TenantTokens: map[string]string{"ten_alpha": "tenant-token-tenant-token-tenant-token-x"}}
	if got := status(scoped, auth.Runtime, http.MethodGet, read); got == http.StatusNoContent {
		t.Errorf("with per-tenant credentials the read credential was served: it names no tenant")
	}
	none := &config.Config{RuntimeToken: run, BenchToken: bench}
	if got := status(none, auth.Runtime, http.MethodGet, read); got != http.StatusUnauthorized {
		t.Errorf("with no read credential configured = %d, want 401", got)
	}
}
