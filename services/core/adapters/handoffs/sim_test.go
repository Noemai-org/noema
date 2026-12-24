package handoffs_test

// The two simulated destinations of the shared table: synthetic/mock_channel, a separate module, built and run here on loopback, behind the conformance suite's wire proxy, which counts what the
// connector sent (A1877). Everything proved with it is "tested against a simulator". SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/handoffs"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

var start = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

var binary struct {
	once sync.Once
	path string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if binary.path != "" {
		_ = os.RemoveAll(filepath.Dir(binary.path))
	}
	os.Exit(code)
}

func simulator(t *testing.T) string {
	t.Helper()
	binary.once.Do(func() {
		dir, err := os.MkdirTemp("", "mock-channel-")
		if err != nil {
			binary.err = err
			return
		}
		binary.path = filepath.Join(dir, "mock-channel")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", binary.path, "./cmd/mock-channel")
		cmd.Dir = filepath.Join("..", "..", "..", "..", "synthetic", "mock_channel")
		if out, err := cmd.CombinedOutput(); err != nil {
			binary.err = errors.New(err.Error() + ": " + string(out))
		}
	})
	if binary.err != nil {
		t.Fatal(binary.err)
	}
	return binary.path
}

// target is one face of one simulator. It implements handofftest.Target.
type target struct {
	kind, face  string
	config      map[string]any
	proxy       *wire.Proxy
	bench, word string
	secrets     []string
}

// startTarget runs a simulator and gives one face of it with the configuration a deployment would write.
func startTarget(t *testing.T, kind, face string) *target {
	t.Helper()
	dir := t.TempDir()
	file := func(n string) string { return filepath.Join(dir, n) }
	s := &target{kind: kind, face: face}
	env := []string{"MOCK_CHANNEL_CLOCK_START=" + start.Format(time.RFC3339), "MOCK_CHANNEL_REPLAY_WINDOW_SECONDS=300", "MOCK_CHANNEL_LOG_FILE=" + file("log"), "MOCK_CHANNEL_CHANNEL_ID=CSYNTHETIC",
		"MOCK_CHANNEL_NOT_JOINED_ID=CNOTJOINED", "MOCK_CHANNEL_TEAM_ID=TSYNTHETIC", "MOCK_CHANNEL_SYSTEM=synthetic-desk", "MOCK_CHANNEL_TENANT=desk-one"}
	for _, n := range []string{"POST_TOKEN", "READ_TOKEN", "HOOK_SECRET", "RECEIPT_SECRET", "STATUS_TOKEN", "BENCH_CREDENTIAL"} {
		s.word = "SYNTHETIC-" + strings.ToLower(n)
		if err := os.WriteFile(file(n), []byte(s.word+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		env, s.secrets = append(env, "MOCK_CHANNEL_"+n+"_FILE="+file(n)), append(s.secrets, s.word)
	}
	runtime, bench := free(t), free(t)
	s.bench = "http://" + bench
	cmd := exec.Command(simulator(t))
	cmd.Env = append(env, "MOCK_CHANNEL_ADDR="+runtime, "MOCK_CHANNEL_BENCH_ADDR="+bench)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	up := false
	for range 200 {
		if res, err := http.Get("http://" + runtime + "/healthz"); err == nil {
			_ = res.Body.Close()
			up = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !up {
		t.Fatal("the simulator did not start")
	}
	p, err := wire.New("http://" + runtime)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	s.proxy = p
	s.config = map[string]any{"base_url": p.URL() + map[string]string{"chat": "/api", "hook": "/hook/v1"}[face], "host": strings.TrimPrefix(p.URL(), "http://"), "synthetic": true,
		"timeout_ms": 5000, "max_answer_bytes": 1 << 20}
	own := map[string]any{"system": "synthetic-desk", "account": "desk-one", "signing_secret_file": file("HOOK_SECRET"), "receipt_secret_file": file("RECEIPT_SECRET"),
		"status_token_file": file("STATUS_TOKEN"), "absence": false}
	if face == "chat" {
		own = map[string]any{"team": "TSYNTHETIC", "channel": "CSYNTHETIC", "bot_id": "BSYNTHPOST", "bot_user": "USYNTHPOST", "post_token_file": file("POST_TOKEN"), "read_token_file": file("READ_TOKEN"),
			"page_limit": 100, "max_pages": 10, "lookback_seconds": 86400}
	}
	for k, v := range own {
		s.config[k] = v
	}
	return s
}

func free(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func (s *target) Builders() map[string]handoffs.Builder { return handoffs.Builders() }
func (s *target) Kind() string                          { return s.kind }
func (s *target) Clock() clock.Clock                    { return clock.NewManual(start) }
func (s *target) TimeoutMS() int64                      { return 20000 }
func (s *target) LoseReply(h string) error              { return s.arm("commit_then_drop", h) }
func (s *target) Vanish(h string) error                 { return s.arm("lying_ack", h) }
func (s *target) Config() json.RawMessage {
	raw, err := json.Marshal(s.config)
	if err != nil {
		panic(err)
	}
	return raw
}

func (s *target) arm(kind, match string) error {
	return s.control("POST", "/control/v1/faults", map[string]any{"fault_id": kind, "kind": kind, "face": s.face, "match": match, "count": 1, "params": map[string]string{}}, nil)
}

// Deliveries counts the writes the connector put on the wire, answered or not. A table case uses one handoff, so all of them are its own.
func (s *target) Deliveries(string) (int, error) {
	s.proxy.Wait()
	attempts, _ := s.proxy.Writes()
	return attempts, nil
}

func (s *target) Arrived(h string) (int, error) {
	var v struct {
		Arrivals []struct{ Text, Reference string }
	}
	err := s.control("GET", "/truth/v1/log", nil, &v)
	n := 0
	for _, a := range v.Arrivals {
		if a.Reference == h || strings.Contains(a.Text, h) {
			n++
		}
	}
	return n, err
}

// control calls the bench listener with the bench credential, which no connector has.
func (s *target) control(method, path string, body, into any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.bench+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.word)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode/100 != 2 {
		return errors.Join(err, errors.New("the bench answered "+res.Status+": "+string(got)))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(got, into)
}
