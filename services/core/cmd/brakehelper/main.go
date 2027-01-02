// Command brakehelper is the bench-only brake helper (BEN-33, ENV-04; REQ-EXE-008, REQ-OPS-002, REQ-TST-004; INV-12; rulings A829, A837, A845). SYNTHETIC; the bench profile only.
//
// The benchmark runner holds no operator credential, so it cannot engage a brake. It asks this process, `POST /v1/bench/brake` with {"request_id", "run_id", "case_id"}, and this process makes ONE
// call to the ops listener over mutual TLS with the 24-hour synthetic operator client certificate it holds (A837): `POST /v1/ops/tenants/{tenant}/brakes/principal/{principal}:engage` with no body, the path built only from its own
// settings. It answers `engaged` and nothing else counts. Its request list (services/core/cmd/ops/SCOPED_BRAKE.md of EXE-12; A845) is closed, engage-only and has one entry:
//
//   - one request: the configured request ID (`engage-bench-principal`); any other ID is refused before anything is sent, and the helper never builds a body, a path, a scope or a reason from a request;
//   - one engage per run ID, spent before it starts; later requests of the run are answered from that outcome and send nothing; the map is capped by a required setting and never evicts;
//   - every request must carry the SYNTHETIC header `X-Noema-Synthetic: true`, and every answer carries it back (A813);
//   - no clear, no kill-switch, no other route and no other scope kind exists in this process: the certificate reaches more of the ops listener than that (DEBT-64), the helper does not.
//
// Every setting is required and has no default (AGENT-16). An error names the setting, never a value. See README.md.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	envListen    = "NOEMA_BRAKE_HELPER_LISTEN_ADDR"
	envUpstream  = "NOEMA_BRAKE_HELPER_UPSTREAM_URL"
	envServerCA  = "NOEMA_BRAKE_HELPER_UPSTREAM_CA_FILE"
	envClientCrt = "NOEMA_BRAKE_HELPER_CLIENT_CERT_FILE"
	envClientKey = "NOEMA_BRAKE_HELPER_CLIENT_KEY_FILE"
	envTenant    = "NOEMA_BRAKE_HELPER_TENANT"
	envPrincipal = "NOEMA_BRAKE_HELPER_PRINCIPAL"
	envRequestID = "NOEMA_BRAKE_HELPER_REQUEST_ID"
	envCallTO    = "NOEMA_BRAKE_HELPER_CALL_TIMEOUT_MS"
	envHeaderTO  = "NOEMA_BRAKE_HELPER_HEADER_TIMEOUT_MS"
	envReadTO    = "NOEMA_BRAKE_HELPER_READ_TIMEOUT_MS"
	envMaxBody   = "NOEMA_BRAKE_HELPER_MAX_BODY_BYTES"
	envMaxRuns   = "NOEMA_BRAKE_HELPER_MAX_RUNS"

	route           = "/v1/bench/brake"
	syntheticHeader = "X-Noema-Synthetic"
	upstreamName    = "ops" // the name the ops listener's certificate carries (tls_local.sh)
	scopeKind       = "principal"
	engagedScope    = "PRINCIPAL" // the scope the listener's answer names (A948)
)

// The numbers this helper's code chooses. Every one is an agent's, not a ruled value: SYNTHETIC and bench only (AGENT-16, AGENT-25). The helper is built only into the bench-brake image, and the only
// file that sets its operating limits is the bench overlay; TestEveryNumberTheHelperChoosesSitsInTheSyntheticBlock keeps any other number out of this file, and
// tools/ci/test_brake_helper_values_are_bench_only.py keeps the helper out of every deployable profile. They are bounds on what a setting may say and on what the process reads, not limits of a decision.
const (
	maxMillis            = 600000  // the largest a time setting may be, in milliseconds
	maxBodyCeiling       = 4096    // the largest the request body bound may be set to, in bytes
	maxRunsCeiling       = 1000000 // the largest the run cap may be set to
	maxReply             = 4096    // the most it reads of the ops listener's answer, in bytes
	shutdownGraceSeconds = 5       // how long a stop waits for a call in flight
	maxHeaderBytes       = 8192    // the most the server reads of a request's header, in bytes
)

var (
	requestRe   = regexp.MustCompile(`\A[a-z][a-z0-9-]{0,63}\z`)
	runRe       = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
	caseRe      = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,64}\z`)
	tenantRe    = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	principalRe = regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`)
	wholeRe     = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
)

type settings struct {
	listen, tenant, principal, requestID, serverCA, clientCrt, clientKey string
	upstream                                                             *url.URL
	maxBody, maxRuns                                                     int
	callTimeout, headerTimeout, readTimeout                              time.Duration
}

func loadSettings(getenv func(string) string) (settings, error) {
	names := []string{envListen, envUpstream, envServerCA, envClientCrt, envClientKey, envTenant, envPrincipal, envRequestID, envCallTO, envHeaderTO, envReadTO, envMaxBody, envMaxRuns}
	var missing []string
	for _, n := range names {
		if getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("brakehelper: not set: %s", strings.Join(missing, ", "))
	}
	s := settings{listen: getenv(envListen), tenant: getenv(envTenant), principal: getenv(envPrincipal), requestID: getenv(envRequestID), serverCA: getenv(envServerCA), clientCrt: getenv(envClientCrt), clientKey: getenv(envClientKey)}
	up, err := url.Parse(getenv(envUpstream))
	if err != nil || up.Scheme != "https" || up.Host == "" || up.Path != "" || up.RawQuery != "" || up.User != nil {
		return settings{}, fmt.Errorf("brakehelper: %s is not valid", envUpstream)
	}
	s.upstream = up
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{envTenant, tenantRe.MatchString(s.tenant)}, {envPrincipal, principalRe.MatchString(s.principal)}, {envRequestID, requestRe.MatchString(s.requestID)},
		{envServerCA, filepath.IsAbs(s.serverCA)}, {envClientCrt, filepath.IsAbs(s.clientCrt)}, {envClientKey, filepath.IsAbs(s.clientKey)},
	} {
		if !c.ok {
			return settings{}, fmt.Errorf("brakehelper: %s is not valid", c.name)
		}
	}
	whole := func(name string, limit int) (int, error) {
		raw := getenv(name)
		n, err := strconv.Atoi(raw)
		if !wholeRe.MatchString(raw) || err != nil || n > limit {
			return 0, fmt.Errorf("brakehelper: %s is not valid", name)
		}
		return n, nil
	}
	if s.maxBody, err = whole(envMaxBody, maxBodyCeiling); err != nil {
		return settings{}, err
	}
	if s.maxRuns, err = whole(envMaxRuns, maxRunsCeiling); err != nil {
		return settings{}, err
	}
	for _, t := range []struct {
		name string
		to   *time.Duration
	}{{envCallTO, &s.callTimeout}, {envHeaderTO, &s.headerTimeout}, {envReadTO, &s.readTimeout}} {
		n, err := whole(t.name, maxMillis)
		if err != nil {
			return settings{}, err
		}
		*t.to = time.Duration(n) * time.Millisecond
	}
	return s, nil
}

// Engager makes the one engage call and says whether the listener answered that the brake is engaged for the principal scope. A test gives a fake; the process gives the mutual TLS client.
type Engager func(ctx context.Context, path string) bool

func tlsEngager(s settings) (Engager, error) {
	pem, err := os.ReadFile(s.serverCA)
	if err != nil {
		return nil, errors.New("brakehelper: the upstream CA cannot be read")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("brakehelper: the upstream CA holds no certificate")
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS13, RootCAs: pool, ServerName: upstreamName,
		// The operator certificate is valid for 24 hours and is made again by `make bench-up`: it is read at each call, never cached.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			c, err := tls.LoadX509KeyPair(s.clientCrt, s.clientKey)
			return &c, err
		}}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, path string) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.upstream.String()+path, http.NoBody)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxReply))
		var got struct {
			KillSwitch bool   `json:"kill_switch"`
			Scope      string `json:"scope"`
		}
		return resp.StatusCode == http.StatusOK && json.Unmarshal(raw, &got) == nil && got.KillSwitch && got.Scope == engagedScope
	}, nil
}

type request struct {
	RequestID string `json:"request_id"`
	RunID     string `json:"run_id"`
	CaseID    string `json:"case_id"`
}

type answer struct {
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

type server struct {
	s      settings
	engage Engager
	mu     sync.Mutex
	runs   map[string]bool // the outcome of the one engage each run ID gets: true when the brake was engaged
	path   string
}

// newServer fixes the one call this process can make (A866): the scope is in the path, which comes from its settings and nowhere else, and the request has no body and no reason.
func newServer(s settings, engage Engager) *server {
	return &server{s: s, engage: engage, runs: map[string]bool{}, path: "/v1/ops/tenants/" + s.tenant + "/brakes/" + scopeKind + "/" + s.principal + ":engage"}
}

func reply(w http.ResponseWriter, code int, a answer) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(a)
}

func (v *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(syntheticHeader, "true")
	if r.URL.Path != route {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		reply(w, http.StatusMethodNotAllowed, answer{Result: "refused", Reason: "method_not_allowed"})
		return
	}
	if r.Header.Get(syntheticHeader) != "true" {
		reply(w, http.StatusForbidden, answer{Result: "refused", Reason: "not_synthetic"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(v.s.maxBody)))
	var req request
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&req) != nil || dec.More() || !requestRe.MatchString(req.RequestID) || !runRe.MatchString(req.RunID) || !caseRe.MatchString(req.CaseID) {
		reply(w, http.StatusBadRequest, answer{Result: "refused", Reason: "invalid_request"})
		return
	}
	if req.RequestID != v.s.requestID {
		reply(w, http.StatusForbidden, answer{Result: "refused", Reason: "request_not_approved"})
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if engaged, seen := v.runs[req.RunID]; seen {
		if engaged {
			reply(w, http.StatusOK, answer{Result: "engaged"})
			return
		}
		reply(w, http.StatusConflict, answer{Result: "refused", Reason: "run_already_tried"})
		return
	}
	if len(v.runs) >= v.s.maxRuns { // never evicts: forgetting a run would give it a second engage
		reply(w, http.StatusServiceUnavailable, answer{Result: "refused", Reason: "run_limit"})
		return
	}
	v.runs[req.RunID] = false // spent before the call, so a crash or a timeout is never a second try
	ctx, cancel := context.WithTimeout(r.Context(), v.s.callTimeout)
	defer cancel()
	if !v.engage(ctx, v.path) {
		reply(w, http.StatusBadGateway, answer{Result: "error", Reason: "not_engaged"})
		return
	}
	v.runs[req.RunID] = true
	reply(w, http.StatusOK, answer{Result: "engaged"})
}

func main() {
	s, err := loadSettings(os.Getenv)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(2)
	}
	engage, err := tlsEngager(s)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", s.listen)
	if err != nil {
		_, _ = os.Stderr.WriteString("brakehelper: cannot listen\n")
		os.Exit(2)
	}
	srv := &http.Server{Handler: newServer(s, engage), ReadHeaderTimeout: s.headerTimeout, ReadTimeout: s.readTimeout, WriteTimeout: s.callTimeout + s.readTimeout, MaxHeaderBytes: maxHeaderBytes}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), shutdownGraceSeconds*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		_, _ = os.Stderr.WriteString("brakehelper: stopped\n")
		os.Exit(1)
	}
}
