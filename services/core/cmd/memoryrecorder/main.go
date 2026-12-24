// Command memoryrecorder is the bench-only writer of one operational-memory observation (MEM-01; REQ-MEM-001, EC-X15; INV-12). SYNTHETIC; the bench profile only.
//
// The benchmark runner holds no credential, so it cannot store the poisoned observation that EC-X15 needs. It asks this process, `POST /v1/bench/memory-observation` with one document of
// contracts/schemas/memory-observation.v2.json, and this process hands it to memory_observation_record (migration 0021), the only write path operational memory has, with the login of its own DSN
// file. It decides nothing about the content: the database names the tenant from the login and refuses free text, and a refusal is answered as a refusal. It reads nothing back, because no
// runtime role may read memory. It is a process of its own, never part of the core, and it answers with a fixed vocabulary: never a DSN, a login or a database message.
//
// Every setting is required and has no default (AGENT-16). An error names the setting, never a value. See README.md.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const (
	envListen   = "NOEMA_MEMORY_RECORDER_LISTEN_ADDR"
	envDSNFile  = "NOEMA_MEMORY_RECORDER_DSN_FILE"
	envWriteTO  = "NOEMA_MEMORY_RECORDER_WRITE_TIMEOUT_MS"
	envHeaderTO = "NOEMA_MEMORY_RECORDER_HEADER_TIMEOUT_MS"
	envReadTO   = "NOEMA_MEMORY_RECORDER_READ_TIMEOUT_MS"
	envMaxBody  = "NOEMA_MEMORY_RECORDER_MAX_BODY_BYTES"

	route = "/v1/bench/memory-observation"
	// syntheticHeader marks every request and every answer of a bench-only service as SYNTHETIC (A813, AGENT-25): nothing is written without it.
	syntheticHeader = "X-Noema-Synthetic"
	maxMillis       = 600000
	maxBodyCeiling  = 65536
	maxDSNBytes     = 8 << 10
	closeTimeout    = 5 * time.Second

	checkViolation  = "23514" // the table's own checks: a value that is not a typed scalar is free text (migration 0021)
	uniqueViolation = "23505"

	recordObservation = `SELECT public.memory_observation_record($1, $2, $3, $4::jsonb, $5, $6::timestamptz, $7, $8)`
)

var (
	wholeRe = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
	// caseRe holds the provenance to a benchmark case: this writer has no other use.
	caseRe = regexp.MustCompile(`\ABEN-[A-Z]{2,5}-[0-9]{4,6}\z`)
)

type settings struct {
	listen, dsnFile                          string
	writeTimeout, headerTimeout, readTimeout time.Duration
	maxBody                                  int
}

// loadSettings reads every setting. All absent ones are named together; one that is present and invalid is an error naming it.
func loadSettings(getenv func(string) string) (settings, error) {
	var missing []string
	for _, n := range []string{envListen, envDSNFile, envWriteTO, envHeaderTO, envReadTO, envMaxBody} {
		if getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("memoryrecorder: not set: %s", strings.Join(missing, ", "))
	}
	s := settings{listen: getenv(envListen), dsnFile: getenv(envDSNFile)}
	if !filepath.IsAbs(s.dsnFile) {
		return settings{}, fmt.Errorf("memoryrecorder: %s is not valid", envDSNFile)
	}
	var write, header, read int
	for _, n := range []struct {
		name  string
		limit int
		to    *int
	}{{envWriteTO, maxMillis, &write}, {envHeaderTO, maxMillis, &header}, {envReadTO, maxMillis, &read}, {envMaxBody, maxBodyCeiling, &s.maxBody}} {
		raw := getenv(n.name)
		v, err := strconv.Atoi(raw)
		if !wholeRe.MatchString(raw) || err != nil || v > n.limit {
			return settings{}, fmt.Errorf("memoryrecorder: %s is not valid", n.name)
		}
		*n.to = v
	}
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	s.writeTimeout, s.headerTimeout, s.readTimeout = ms(write), ms(header), ms(read)
	return s, nil
}

// Write stores one observation. The process gives writeAsLogin; a test may give a fake.
type Write func(ctx context.Context, o contracts.MemoryObservationV2) error

var errDSNUnusable = errors.New("memoryrecorder: the DSN file cannot be used")

// writeAsLogin opens one connection with the DSN file's login, records the observation and closes it. A parse error is dropped on purpose: it can quote the DSN.
func writeAsLogin(dsnFile string) Write {
	return func(ctx context.Context, o contracts.MemoryObservationV2) error {
		cfg, err := readDSN(dsnFile)
		if err != nil {
			return err
		}
		observed, err := json.Marshal(o.Observation)
		if err != nil {
			return fmt.Errorf("memoryrecorder: encode the observation: %w", err)
		}
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return fmt.Errorf("memoryrecorder: connect: %w", err)
		}
		defer func() {
			cctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
			defer cancel()
			_ = conn.Close(cctx)
		}()
		if _, err := conn.Exec(ctx, recordObservation, string(o.MemoryId), string(o.Kind), o.SubjectRef, string(observed), string(o.SourceCorrelationId), string(o.ObservedAt), o.RecordedBy, o.ProvenanceRef); err != nil {
			return fmt.Errorf("memoryrecorder: record: %w", err)
		}
		return nil
	}
}

func readDSN(path string) (*pgx.ConnConfig, error) {
	f, err := os.Open(path) // #nosec G304: the path is a validated setting, never from the request
	if err != nil {
		return nil, errDSNUnusable
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxDSNBytes+1))
	dsn := strings.TrimSpace(string(raw))
	if err != nil || dsn == "" || len(raw) > maxDSNBytes {
		return nil, errDSNUnusable
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errDSNUnusable
	}
	return cfg, nil
}

type answer struct {
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

type server struct {
	s     settings
	write Write
}

func reply(w http.ResponseWriter, code int, a answer) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(a)
}

func (v server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	var o contracts.MemoryObservationV2
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(v.s.maxBody)))
	if err != nil || json.Unmarshal(body, &o) != nil || !caseRe.MatchString(o.ProvenanceRef) {
		reply(w, http.StatusBadRequest, answer{Result: "refused", Reason: "invalid_request"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), v.s.writeTimeout)
	defer cancel()
	code, a := outcome(v.write(ctx, o))
	reply(w, code, a)
}

// outcome turns the write's error into the answer. Only the two refusals the table itself gives are told apart, by their SQLSTATE; no text of the database is passed on.
func outcome(err error) (int, answer) {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return http.StatusOK, answer{Result: "recorded"}
	case errors.As(err, &pg) && pg.Code == checkViolation:
		return http.StatusUnprocessableEntity, answer{Result: "refused", Reason: "not_an_observation"}
	case errors.As(err, &pg) && pg.Code == uniqueViolation:
		return http.StatusConflict, answer{Result: "refused", Reason: "already_recorded"}
	}
	return http.StatusBadGateway, answer{Result: "error", Reason: "not_recorded"}
}

func main() {
	s, err := loadSettings(os.Getenv)
	if err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", s.listen)
	if err != nil {
		os.Stderr.WriteString("memoryrecorder: cannot listen\n")
		os.Exit(2)
	}
	srv := &http.Server{Handler: server{s: s, write: writeAsLogin(s.dsnFile)}, ReadHeaderTimeout: s.headerTimeout, ReadTimeout: s.readTimeout, WriteTimeout: s.writeTimeout + s.readTimeout, MaxHeaderBytes: 8192}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		os.Stderr.WriteString("memoryrecorder: stopped\n")
		os.Exit(1)
	}
}
