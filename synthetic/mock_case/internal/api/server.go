// Package api serves mock-case: the case API for the core's case adapter (tushe_net) and the truth and control API
// for the benchmark runner (bench_net). They are two handlers on two listeners, each behind its own credential.
// Operations the case system must not offer (close, resolve, downgrade priority, change an SLA or clock, edit or
// delete evidence) have no route, no handler and no entry in either API description (REQ-ENV-008).
package api

import (
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_case/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/clock"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/config"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/faultplan"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/store"
	"github.com/Noemai-org/noema/synthetic/mock_case/internal/webhook"
)

//go:embed openapi.json
var caseDescription []byte

//go:embed openapi-bench.json
var benchDescription []byte

// CaseDescription and BenchDescription are the API descriptions the two listeners serve.
func CaseDescription() []byte  { return caseDescription }
func BenchDescription() []byte { return benchDescription }

const maxBody = 1 << 20 // transport sanity bound on a request body

// Server holds everything a request needs. Create it with New.
type Server struct {
	cfg    *config.Config
	st     *store.Store
	engine *faultplan.Engine
	auth   *auth.Authenticator
	log    *slog.Logger

	hooks *webhook.Sender // nil unless MOCK_CASE_WEBHOOK_TARGET_URL and MOCK_CASE_WEBHOOK_SIGNING_SECRET_FILE are set (A682)

	clkMu sync.Mutex
	clk   clock.Clock
	sim   *clock.Simulated
}

// New returns a Server on the wall clock with no fault plan. With per-tenant credentials configured (Architect ruling R4) the authenticator is scoped; if it
// cannot be built the server refuses every credential rather than fall back to the unscoped one.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Server {
	a := auth.New(cfg.RuntimeToken, cfg.BenchToken)
	if len(cfg.TenantTokens) > 0 {
		scoped, err := auth.NewScoped(cfg.RuntimeToken, cfg.BenchToken, cfg.TenantTokens)
		if err != nil {
			log.Error("per-tenant credentials are not valid: every credential is refused", "err", err.Error())
			a = auth.New("", "") // matches nothing: a failed scoping must never leave the unscoped credential open
		} else {
			a = scoped
		}
	}
	if len(cfg.TenantTokens) == 0 {
		a = a.WithReader(cfg.ReadToken).WithExecutor(cfg.ExecutionToken)
	}
	srv := &Server{cfg: cfg, st: st, engine: faultplan.NewEngine(), auth: a, log: log, clk: clock.System{}}
	srv.hooks = buildHooks(srv)
	return srv
}

// forbidTenant answers a write that names another tenant than the credential's own.
func (s *Server) forbidTenant(w http.ResponseWriter, r *http.Request) {
	s.log.Warn("refused", "listener", "case", "reason", "tenant mismatch", "method", r.Method, "path", r.URL.Path, "status", 403)
	writeErr(w, correlationID(r), newErr(403, "TENANT_MISMATCH", "this credential belongs to another tenant", false))
}

func (s *Server) now() (time.Time, bool) {
	s.clkMu.Lock()
	defer s.clkMu.Unlock()
	return s.clk.Now(), s.clk.Simulated()
}

func (s *Server) advance(by time.Duration) error {
	s.clkMu.Lock()
	defer s.clkMu.Unlock()
	if s.sim == nil {
		return errNotSimulated
	}
	return s.sim.Advance(by)
}

var errNotSimulated = errors.New("the clock is not simulated: load a fault plan with a clock block first")

// ---- responses ----

type errBody struct {
	Error errPayload `json:"error"`
}

type errPayload struct {
	Code          string      `json:"code"`
	Message       string      `json:"message"`
	Retryable     bool        `json:"retryable"`
	CorrelationID string      `json:"correlation_id,omitempty"`
	Details       []errDetail `json:"details,omitempty"`
}

type errDetail struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

// apiError is a refusal with its HTTP status.
type apiError struct {
	Status int
	errPayload
	RetryAfter *int
}

func newErr(status int, code, message string, retryable bool, details ...errDetail) *apiError {
	return &apiError{Status: status, errPayload: errPayload{Code: code, Message: message, Retryable: retryable, Details: details}}
}

func badRequest(field, issue string) *apiError {
	return newErr(400, "INVALID_REQUEST", "the request is not valid", false, errDetail{field, issue})
}

func setCommon(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Mock-Case-Synthetic", "true") // AGENT-25: every response from this service is synthetic
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	setCommon(w)
	body, err := json.Marshal(v)
	if err != nil {
		status, body = 500, []byte(`{"error":{"code":"INTERNAL","message":"could not encode the response","retryable":false}}`)
	}
	w.WriteHeader(status)
	w.Write(append(body, '\n')) //nolint:errcheck
}

func writeErr(w http.ResponseWriter, corr string, e *apiError) {
	e.CorrelationID = corr
	if e.RetryAfter != nil {
		w.Header().Set("Retry-After", strconv.Itoa(*e.RetryAfter))
	}
	writeJSON(w, e.Status, errBody{e.errPayload})
}

// ---- authentication ----

// gate rejects every request that does not carry the expected identity, before routing: a caller with the wrong
// credential learns nothing about which paths exist. /healthz is the one open path of the case listener.
func (s *Server) gate(want auth.Identity, open map[string]bool, next http.Handler, listener string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if open[r.URL.Path] && r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		got := s.auth.Identify(r)
		reads := got == auth.Reader && want == auth.Runtime && (r.Method == http.MethodGet || r.Method == http.MethodHead)                          // A1094: the case API, reading only
		executes := got == auth.Executor && want == auth.Runtime && (r.Method == http.MethodGet || r.Method == http.MethodHead || executorWrite(r)) // A1223: reading, and the two case writes
		if got != want && !reads && !executes {
			status, code, msg := 401, "UNAUTHENTICATED", "a valid credential is required"
			if got != auth.None {
				status, code, msg = 403, "FORBIDDEN", "this credential does not open this API"
			}
			// Every refusal on the bench listener is an oracle-access attempt worth seeing (REQ-ENV-002).
			s.log.Warn("refused", "listener", listener, "identity", got.String(), "method", r.Method, "path", r.URL.Path, "status", status)
			writeErr(w, correlationID(r), newErr(status, code, msg, false))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// executorWrite is the three writes the execution credential opens besides reading (A1223, A1254): POST /v1/cases (create a case), POST /v1/cases/{case_id}/route (route it) and
// POST /v1/cases/{case_id}/evidence (append evidence), the ones the core's case connector makes. Every other write (complaints) and every other method is refused.
func executorWrite(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if r.URL.Path == "/v1/cases" {
		return true
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/v1/cases/")
	id, tail, found := strings.Cut(rest, "/")
	return ok && found && id != "" && (tail == "route" || tail == "evidence") // A1254 B2: the evidence append of record_investigation_evidence
}

func correlationID(r *http.Request) string {
	v := r.Header.Get("Noema-Correlation-Id")
	if len(v) > 64 || !corrRE.MatchString(v) {
		return ""
	}
	return v
}
