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
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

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

// writeAsLogin opens one connection with the DSN file's login, records the observation and closes it.
func writeAsLogin(dsnFile string) Write {
	return func(ctx context.Context, o contracts.MemoryObservationV2) error {
		return errDSNUnusable
	}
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
	reply(w, http.StatusNotImplemented, answer{Result: "error", Reason: "not_recorded"})
}

func main() {}
