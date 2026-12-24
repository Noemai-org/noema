package webhook_test

// The simulator of the tests: synthetic/mock_channel, a separate module, built and run here (A1877). Everything a test proves with it is "tested against a simulator". SYNTHETIC.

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

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	tenant  = "ten_synthetic01"
	team    = "TSYNTHETIC"
	channel = "CSYNTHETIC"
	botUser = "USYNTHPOST" // the identity the simulator gives the posting credential
	botID   = "BSYNTHPOST"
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

type sim struct {
	t        *testing.T
	dir      string
	url      string // the runtime listener
	host     string
	bench    string
	clk      *clock.Manual // moves with the simulator's clock
	secrets  []string
	benchKey string
}

func (s *sim) file(name string) string { return filepath.Join(s.dir, name) }

func startSim(t *testing.T) *sim {
	t.Helper()
	s := &sim{t: t, dir: t.TempDir(), clk: clock.NewManual(start)}
	env := []string{"MOCK_CHANNEL_CLOCK_START=" + start.Format(time.RFC3339), "MOCK_CHANNEL_REPLAY_WINDOW_SECONDS=300", "MOCK_CHANNEL_LOG_FILE=" + s.file("log"), "MOCK_CHANNEL_CHANNEL_ID=" + channel,
		"MOCK_CHANNEL_NOT_JOINED_ID=CNOTJOINED", "MOCK_CHANNEL_TEAM_ID=" + team, "MOCK_CHANNEL_SYSTEM=synthetic-desk", "MOCK_CHANNEL_TENANT=desk-one"}
	for _, n := range []string{"POST_TOKEN", "READ_TOKEN", "HOOK_SECRET", "RECEIPT_SECRET", "STATUS_TOKEN", "BENCH_CREDENTIAL"} {
		value := "SYNTHETIC-" + strings.ToLower(n)
		if err := os.WriteFile(s.file(n), []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		env, s.secrets, s.benchKey = append(env, "MOCK_CHANNEL_"+n+"_FILE="+s.file(n)), append(s.secrets, value), value
	}
	runtime, bench := free(t), free(t)
	s.host, s.url, s.bench = runtime, "http://"+runtime, "http://"+bench
	cmd := exec.Command(simulator(t))
	cmd.Env = append(env, "MOCK_CHANNEL_ADDR="+runtime, "MOCK_CHANNEL_BENCH_ADDR="+bench)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for range 200 {
		if res, err := http.Get(s.url + "/healthz"); err == nil {
			_ = res.Body.Close()
			return s
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("the simulator did not start")
	return nil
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

// control calls the bench listener with the bench credential, which no connector has.
func (s *sim) control(method, path string, body, into any) error {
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
	req.Header.Set("Authorization", "Bearer "+s.benchKey)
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

func (s *sim) must(method, path string, body, into any) {
	s.t.Helper()
	if err := s.control(method, path, body, into); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sim) advance(seconds int64) error {
	if err := s.control("POST", "/control/v1/clock", map[string]int64{"advance_seconds": seconds}, nil); err != nil {
		return err
	}
	s.clk.Advance(time.Duration(seconds) * time.Second)
	return nil
}

type arrival struct {
	Face      string          `json:"face"`
	TS        string          `json:"ts"`
	Channel   string          `json:"channel"`
	BotID     string          `json:"bot_id"`
	Text      string          `json:"text"`
	Metadata  json.RawMessage `json:"metadata"`
	Reference string          `json:"reference"`
	Body      string          `json:"body"`
}

type truth struct {
	InFlight int       `json:"in_flight"`
	Arrivals []arrival `json:"arrivals"`
}

// arrived is what the simulator's own log says really arrived.
func (s *sim) arrived() (truth, error) {
	var v truth
	err := s.control("GET", "/truth/v1/log", nil, &v)
	return v, err
}

func (s *sim) count() int {
	s.t.Helper()
	v, err := s.arrived()
	if err != nil {
		s.t.Fatal(err)
	}
	return len(v.Arrivals)
}

func (s *sim) arm(face, kind, match string, count int, params map[string]string) error {
	return s.control("POST", "/control/v1/faults", map[string]any{"fault_id": "f1", "kind": kind, "face": face, "match": match, "count": count, "params": params}, nil)
}
