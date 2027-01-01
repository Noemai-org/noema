// Command policypublisher is the bench-only policy publisher (BEN-03, ENV-04; REQ-TRU-005, REQ-OPS-003, REQ-TST-004; INV-09, INV-12, INV-22; rulings A791, A796, A799). SYNTHETIC; the bench profile only.
//
// The benchmark runner holds no credential and cannot publish a policy. It asks this process, `POST /v1/bench/policy-publish` with {"document_id", "run_id", "case_id"}, and this process runs
// the policypublish command with its OWN credentials (its database login's DSN file and the admin key directory, both read-only mounts). It answers `published` or `already_published` and
// nothing else counts. No operator certificate is involved (A796). It adds no capability of its own:
//
//   - one document: the configured document ID (the bench's own, set by its compose overlay, never named here) is the whole allowlist, and the pack file it publishes is pinned by its SHA-256: each request reads the file once, checks those bytes and gives the command a private copy of exactly them, so a pack
//     that changed on disk is refused, and one changed after the check cannot reach the command;
//   - one publish per run ID: the first request of a run executes the command once, whatever its outcome; later requests of the same run are answered from that outcome and execute nothing;
//   - it reads nothing of the request but three short identifiers, answers with a fixed vocabulary, and never echoes a path, a DSN, a login, a key or the command's output.
//
// Every setting is required and has no default (AGENT-16). An error names the setting, never a value. See README.md.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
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
	envListen     = "NOEMA_POLICY_PUBLISHER_LISTEN_ADDR"
	envDocument   = "NOEMA_POLICY_PUBLISHER_DOCUMENT_ID"
	envTenant     = "NOEMA_POLICY_PUBLISHER_TENANT"
	envPackDir    = "NOEMA_POLICY_PUBLISHER_PACK_DIR"
	envPackFile   = "NOEMA_POLICY_PUBLISHER_PACK_FILE"
	envPackSHA    = "NOEMA_POLICY_PUBLISHER_PACK_SHA256"
	envDSNFile    = "NOEMA_POLICY_PUBLISHER_DSN_FILE"
	envKeyDir     = "NOEMA_POLICY_PUBLISHER_KEY_DIR"
	envKeyActive  = "NOEMA_POLICY_PUBLISHER_KEY_MAX_ACTIVE"
	envBinary     = "NOEMA_POLICY_PUBLISHER_BINARY"
	envRunTimeout = "NOEMA_POLICY_PUBLISHER_RUN_TIMEOUT_MS"
	envHeaderTO   = "NOEMA_POLICY_PUBLISHER_HEADER_TIMEOUT_MS"
	envReadTO     = "NOEMA_POLICY_PUBLISHER_READ_TIMEOUT_MS"
	envMaxBody    = "NOEMA_POLICY_PUBLISHER_MAX_BODY_BYTES"
	envMaxRuns    = "NOEMA_POLICY_PUBLISHER_MAX_RUNS"
	route         = "/v1/bench/policy-publish"
	// syntheticHeader marks every request and every answer of a bench-only service as SYNTHETIC (A813, AGENT-25): the request must carry it with the value `true` or nothing runs, and every answer carries it back.
	syntheticHeader = "X-Noema-Synthetic"
	maxMillis       = 600000
	maxBodyCeiling  = 4096
	maxOutput       = 64 << 10
	maxPack         = 8 << 20
	maxRunsCeiling  = 1000000
)

var (
	documentRe    = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}\z`)
	runRe         = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
	caseRe        = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,64}\z`)
	correlationRe = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`) // common.v1 CorrelationId
	tenantRe      = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	fileRe        = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	shaRe         = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
	wholeRe       = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
)

type settings struct {
	listen, document, tenant, packDir, packFile, packSHA, dsnFile, keyDir, binary string
	keyMaxActive, maxBody, maxRuns                                                int
	runTimeout, headerTimeout, readTimeout                                        time.Duration
}

// loadSettings reads every setting. All absent ones are named together; one that is present and invalid is an error naming it.
func loadSettings(getenv func(string) string) (settings, error) {
	names := []string{envListen, envDocument, envTenant, envPackDir, envPackFile, envPackSHA, envDSNFile, envKeyDir, envKeyActive, envBinary, envRunTimeout, envHeaderTO, envReadTO, envMaxBody, envMaxRuns}
	var missing []string
	for _, n := range names {
		if getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("policypublisher: not set: %s", strings.Join(missing, ", "))
	}
	s := settings{listen: getenv(envListen), document: getenv(envDocument), tenant: getenv(envTenant), packDir: getenv(envPackDir), packFile: getenv(envPackFile),
		packSHA: getenv(envPackSHA), dsnFile: getenv(envDSNFile), keyDir: getenv(envKeyDir), binary: getenv(envBinary)}
	check := func(name string, ok bool) error {
		if !ok {
			return fmt.Errorf("policypublisher: %s is not valid", name)
		}
		return nil
	}
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{envDocument, documentRe.MatchString(s.document)}, {envTenant, tenantRe.MatchString(s.tenant)}, {envPackFile, fileRe.MatchString(s.packFile)}, {envPackSHA, shaRe.MatchString(s.packSHA)},
		{envPackDir, filepath.IsAbs(s.packDir)}, {envDSNFile, filepath.IsAbs(s.dsnFile)}, {envKeyDir, filepath.IsAbs(s.keyDir)}, {envBinary, filepath.IsAbs(s.binary)},
	} {
		if err := check(c.name, c.ok); err != nil {
			return settings{}, err
		}
	}
	whole := func(name string, limit int) (int, error) {
		raw := getenv(name)
		n, err := strconv.Atoi(raw)
		if !wholeRe.MatchString(raw) || err != nil || n > limit {
			return 0, fmt.Errorf("policypublisher: %s is not valid", name)
		}
		return n, nil
	}
	var err error
	if s.keyMaxActive, err = whole(envKeyActive, 16); err != nil {
		return settings{}, err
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
	}{{envRunTimeout, &s.runTimeout}, {envHeaderTO, &s.headerTimeout}, {envReadTO, &s.readTimeout}} {
		n, err := whole(t.name, maxMillis)
		if err != nil {
			return settings{}, err
		}
		*t.to = time.Duration(n) * time.Millisecond
	}
	return s, nil
}

// Runner executes the policypublish command with the given arguments and returns the one-line JSON it printed (bounded). A test gives a fake; the process gives execRunner.
type Runner func(ctx context.Context, binary string, args []string) ([]byte, error)

func execRunner(ctx context.Context, binary string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204: the binary and every argument come from validated settings, never from the request
	cmd.Env = []string{}                             // no inherited environment: nothing but its flags and the mounted files
	var out limited
	cmd.Stdout = &out
	err := cmd.Run()
	return out.buf.Bytes(), err
}

// limited keeps the first maxOutput bytes and drops the rest.
type limited struct{ buf bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if room := maxOutput - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

type request struct {
	DocumentID string `json:"document_id"`
	RunID      string `json:"run_id"`
	CaseID     string `json:"case_id"`
}

type answer struct {
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
	// CorrelationID names the conversation of the Record that holds the publication; only a publication has one.
	CorrelationID string `json:"correlation_id,omitempty"`
}

type server struct {
	s   settings
	run Runner
	mu  sync.Mutex
	// runs holds the outcome of the one execution each run ID gets (A799): the correlation ID of its publication when the document is in force, empty when it is not.
	runs map[string]string
}

func newServer(s settings, run Runner) *server {
	return &server{s: s, run: run, runs: map[string]string{}}
}

// snapshot reads the pack file once, checks those bytes against the pinned hash and writes exactly those bytes into a private directory, which the command is given instead of the mounted one
// (Codex on noema#1121): a file replaced on the host after the check can never reach the command, because the command reads the copy, not the path that was checked. It returns the directory
// (the caller removes it) or false when the file is missing, over the size bound or not the pinned bytes.
func (v *server) snapshot() (string, bool) {
	f, err := os.Open(filepath.Join(v.s.packDir, v.s.packFile)) // the name is a validated single path element
	if err != nil {
		return "", false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPack+1))
	sum := sha256.Sum256(data)
	if err != nil || len(data) > maxPack || hex.EncodeToString(sum[:]) != v.s.packSHA {
		return "", false
	}
	dir, err := os.MkdirTemp("", "policypublisher-")
	if err != nil {
		return "", false
	}
	if os.WriteFile(filepath.Join(dir, v.s.packFile), data, 0o400) != nil {
		_ = os.RemoveAll(dir)
		return "", false
	}
	return dir, true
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
	if err != nil || dec.Decode(&req) != nil || dec.More() || !documentRe.MatchString(req.DocumentID) || !runRe.MatchString(req.RunID) || !caseRe.MatchString(req.CaseID) {
		reply(w, http.StatusBadRequest, answer{Result: "refused", Reason: "invalid_request"})
		return
	}
	if req.DocumentID != v.s.document {
		reply(w, http.StatusForbidden, answer{Result: "refused", Reason: "document_not_approved"})
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if published, seen := v.runs[req.RunID]; seen {
		if published != "" {
			reply(w, http.StatusOK, answer{Result: "already_published", CorrelationID: published})
			return
		}
		reply(w, http.StatusConflict, answer{Result: "refused", Reason: "run_already_tried"})
		return
	}
	if len(v.runs) >= v.s.maxRuns { // the map never evicts: forgetting a run would give it a second execution; a full map refuses new runs (SR on noema#1121, A813)
		reply(w, http.StatusServiceUnavailable, answer{Result: "refused", Reason: "run_limit"})
		return
	}
	v.runs[req.RunID] = "" // the run's one execution is spent before it starts, so a crash or a timeout is never a second try
	dir, ok := v.snapshot()
	if !ok {
		reply(w, http.StatusConflict, answer{Result: "refused", Reason: "pack_not_pinned"})
		return
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(r.Context(), v.s.runTimeout)
	defer cancel()
	out, _ := v.run(ctx, v.s.binary, []string{"--tenant", v.s.tenant, "--pack-dir", dir, "--pack-file", v.s.packFile, "--dsn-file", v.s.dsnFile,
		"--key-dir", v.s.keyDir, "--key-max-active", strconv.Itoa(v.s.keyMaxActive)})
	var line struct {
		Result        string `json:"result"`
		Policy        string `json:"policy"`
		CorrelationID string `json:"correlation_id"`
	}
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	if json.Unmarshal(lines[len(lines)-1], &line) != nil || line.Policy != v.s.document || !correlationRe.MatchString(line.CorrelationID) || (line.Result != "published" && line.Result != "already_published") {
		reply(w, http.StatusBadGateway, answer{Result: "error", Reason: "not_published"})
		return
	}
	v.runs[req.RunID] = line.CorrelationID
	reply(w, http.StatusOK, answer{Result: line.Result, CorrelationID: line.CorrelationID})
}

func main() {
	s, err := loadSettings(os.Getenv)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", s.listen)
	if err != nil {
		_, _ = os.Stderr.WriteString("policypublisher: cannot listen\n")
		os.Exit(2)
	}
	srv := &http.Server{Handler: newServer(s, execRunner), ReadHeaderTimeout: s.headerTimeout, ReadTimeout: s.readTimeout, WriteTimeout: s.runTimeout + s.readTimeout, MaxHeaderBytes: 8192}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		_, _ = os.Stderr.WriteString("policypublisher: stopped\n")
		os.Exit(1)
	}
}
