package outcomee2e_test

// The enterprise the end-to-end tests write to (A2309): the real synthetic/mock_ledger binary, one process per test over its own PostgreSQL database, with a fault proxy on the wire between it and the
// core's connector. A fault is either the target's own, armed through its control listener, or the wire's (platform/connectorsdk/conformance/wire): a real connection that really fails. Nothing is a stub
// that returns an error (AGENT-12). The credentials are SYNTHETIC values made for the run (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

var (
	buildOnce sync.Once
	buildPath string
	buildErr  error
)

func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "synthetic", "mock_ledger", "go.mod")); err != nil {
		t.Fatalf("cannot find synthetic/mock_ledger above the test's directory: %v", err)
	}
	return dir
}

// buildLedger builds the target's binary once per test binary, into a temporary directory, never inside the repository.
func buildLedger(t testing.TB) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "mock-ledger-bin-")
		if err != nil {
			buildErr = err
			return
		}
		buildPath = filepath.Join(dir, "mock-ledger")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", buildPath, "./cmd/mock-ledger")
		cmd.Dir = filepath.Join(repoRoot(t), "synthetic", "mock_ledger")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build mock-ledger: %v: %s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return buildPath
}

// syncBuffer is a bytes.Buffer that the writer goroutine of os/exec and a reader (the harness, waiting for the process's first log line) may use at once.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// listening is the line synthetic/mock_ledger/cmd/mock-ledger/main.go logs once both listeners are bound, with the addresses actually bound. It is a contract between this harness and that binary: if
// the text changes there, every harness waits a minute and fails with the process log (a clear failure, not a flake).
var listening = regexp.MustCompile(`mock_ledger \(SYNTHETIC\) listening runtime=(\S+) bench=(\S+)`)

// parseListening reads the runtime and bench addresses from the process log, if it has reported them. The process is started on port 0 and holds its listeners from the first instant: no port is chosen
// before it is bound, so another process cannot win it in between (noema#525). A listener on any interface but the loopback is refused.
func parseListening(log string) (runtime, bench string, ok bool, err error) {
	m := listening.FindStringSubmatch(log)
	if m == nil {
		return "", "", false, nil
	}
	for _, a := range m[1:] {
		host, port, splitErr := net.SplitHostPort(a)
		if splitErr != nil || host != "127.0.0.1" || port == "" || port == "0" {
			return "", "", false, fmt.Errorf("mock-ledger reported the address %q: want 127.0.0.1 and a bound port", a)
		}
	}
	return m[1], m[2], true, nil
}

func writeSecret(t testing.TB, dir, name, value string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func randomHex(t testing.TB) string {
	t.Helper()
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

// target is a running mock-ledger: the address the connector uses (the wire's), the two runtime credential files the connector reads, and the control and truth listener, which only this file uses.
type target struct {
	URL                 string
	ReadFile, WriteFile string
	wire                *wire.Proxy
	benchURL, benchCred string
}

// healthClient bounds each readiness probe, so a process that accepted the connection and then hangs cannot stall the wait loop.
var healthClient = &http.Client{Timeout: 5 * time.Second}

func startLedger(t *testing.T) *target {
	t.Helper()
	bin := buildLedger(t)
	_, dsn := testpg.NewDatabase(t) // the target's own database: Noema never reads it
	dir := t.TempDir()
	tg := &target{ReadFile: writeSecret(t, dir, "read", randomHex(t)), WriteFile: writeSecret(t, dir, "write", randomHex(t)), benchCred: randomHex(t)}
	logs := &syncBuffer{}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "MOCK_LEDGER_TENANT_ID="+tenant, "MOCK_LEDGER_DSN_FILE="+writeSecret(t, dir, "dsn", dsn),
		"MOCK_LEDGER_READ_CREDENTIAL_FILE="+tg.ReadFile, "MOCK_LEDGER_WRITE_CREDENTIAL_FILE="+tg.WriteFile, "MOCK_LEDGER_BENCH_CREDENTIAL_FILE="+writeSecret(t, dir, "bench", tg.benchCred),
		"MOCK_LEDGER_ADDR=127.0.0.1:0", "MOCK_LEDGER_BENCH_ADDR=127.0.0.1:0")
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mock-ledger: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
		if t.Failed() {
			t.Logf("mock-ledger log:\n%s", logs.String())
		}
	})
	runtime, bench := boundAddrs(t, logs, exited)
	tg.benchURL = "http://" + bench
	wait, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for {
		if resp, err := healthClient.Get("http://" + runtime + "/healthz"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if wait.Err() != nil {
			t.Fatalf("mock-ledger did not become healthy; log:\n%s", logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	proxy, err := wire.New("http://" + runtime)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proxy.Close)
	tg.wire, tg.URL = proxy, proxy.URL()
	tg.load(t, txRecord)
	return tg
}

// boundAddrs waits for the process to report the addresses it bound. If the process exits first it fails at once with its log (not after a timeout).
func boundAddrs(t testing.TB, logs *syncBuffer, exited <-chan struct{}) (runtime, bench string) {
	t.Helper()
	deadline := time.After(time.Minute)
	for {
		r, b, ok, err := parseListening(logs.String())
		if err != nil {
			t.Fatalf("%v; log:\n%s", err, logs.String())
		}
		if ok {
			return r, b
		}
		select {
		case <-exited:
			t.Fatalf("mock-ledger stopped before it reported its addresses; log:\n%s", logs.String())
		case <-deadline:
			t.Fatalf("mock-ledger did not report its addresses within a minute; log:\n%s", logs.String())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// do is the TEST-ONLY control and truth client of DEC-2026-10-26 Amendment 1. It exists in _test.go files of this package only; boundary_test.go fails if any other file under services/ names a control
// or truth path or the bench credential. It plays what the benchmark runner plays. The runtime never calls these paths.
func (tg *target) do(t testing.TB, method, path string, body any) []byte {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, tg.benchURL+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tg.benchCred)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode/100 != 2 {
		t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, out)
	}
	return out
}

// load gives the target one FAILED debit under each id, for the reversal the tests write.
func (tg *target) load(t testing.TB, ids ...string) {
	t.Helper()
	for _, id := range ids {
		tg.loadLabelled(t, id, "SYNTHETIC failed debit")
	}
}

func (tg *target) loadLabelled(t testing.TB, id, label string) {
	t.Helper()
	tg.do(t, http.MethodPost, "/control/v1/load", map[string]any{id: map[string]any{"kind": "DEBIT", "status": "FAILED", "amount_minor": amountMinor, "currency": "XXX", "corrected_minor": 0, "label": label}})
}

// arm arms one of the target's own faults on the next write to a record.
func (tg *target) arm(t testing.TB, kind, record string) {
	t.Helper()
	tg.do(t, http.MethodPost, "/control/v1/faults", map[string]any{"fault_id": "flt_" + strings.ToLower(kind), "kind": kind, "match": map[string]string{"ref": "fin.transaction:" + record, "operation": "apply"},
		"params": map[string]any{}, "count": 1})
}

// effect is one effect the target holds: its own truth, never the core's view of it.
type effect struct {
	Ref            string `json:"effect_ref"`
	Command        string `json:"command"`
	IdempotencyKey string `json:"idempotency_key"`
	Subject        string `json:"subject"`
	SlotKey        string `json:"slot_key"`
}

func (tg *target) effects(t testing.TB) []effect {
	t.Helper()
	var s struct {
		Effects []effect `json:"effects"`
	}
	if err := json.Unmarshal(tg.do(t, http.MethodGet, "/truth/v1/state", nil), &s); err != nil {
		t.Fatal(err)
	}
	return s.Effects
}

// writes counts the writes that reached the target and the effects it holds. A write is counted at the wire, so one the wire lost before the target is counted too: it was sent, and what matters is that
// it is never sent twice. A write the target refused for its credential (401) is not one it received.
func (tg *target) writes(t testing.TB) (received, committed int) {
	t.Helper()
	for _, e := range tg.wire.Entries() {
		if e.Write && e.UpstreamStatus != http.StatusUnauthorized {
			received++
		}
	}
	return received, len(tg.effects(t))
}

// lostReplies counts the writes the target answered and the caller never heard: the fault really happened.
func (tg *target) lostReplies() int {
	n := 0
	for _, e := range tg.wire.Entries() {
		if e.Write && e.Forwarded && e.Outcome == "dropped" {
			n++
		}
	}
	return n
}

// The wire faults the tests use, each on the next request only. The hold is longer than the plan step's timeout, so the caller gives up first.
const holdMS = "3500"

func onNextWrite(e wire.Effect) wire.Rule {
	return wire.Rule{Effect: e, Method: "WRITE", Count: 1, Params: map[string]string{"delay_ms": holdMS, "status": "503"}}
}

func onNextRead(e wire.Effect) wire.Rule {
	return wire.Rule{Effect: e, Method: http.MethodGet, Count: 1, Params: map[string]string{"delay_ms": holdMS, "status": "503"}}
}

func (tg *target) fault(t testing.TB, r wire.Rule) {
	t.Helper()
	if err := tg.wire.Arm(r); err != nil {
		t.Fatal(err)
	}
}
