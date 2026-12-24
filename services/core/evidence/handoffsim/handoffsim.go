// Package handoffsim starts the simulated handoff destinations for the tests of the composition (EXE-18; A1870, A1877; AGENT-12, AGENT-25). cmd/core imports no adapter and names no kind, so its tests ask
// here for "one destination of every kind this build has". The target is synthetic/mock_channel, a separate module, built and run on loopback. Test support only: nothing outside a _test.go file
// imports it. Everything proved with it is "tested against a simulator". SYNTHETIC.
package handoffsim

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
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/handoffsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Destination is one fresh simulator and the configuration one kind of connector needs for it.
type Destination struct {
	Kind          string
	Config        json.RawMessage
	face          string
	bench, secret string
}

var built struct {
	once sync.Once
	path string
	err  error
}

// Cleanup removes the simulator's binary. A TestMain may call it.
func Cleanup() {
	if built.path != "" {
		_ = os.RemoveAll(filepath.Dir(built.path))
	}
}

// Kinds is every kind of connector this build has, in order.
func Kinds() []string {
	var out []string
	for k := range handoffsource.Builders() {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Start runs a simulator that starts at the given time and gives the destination of the kind for the tenant. root is the repository's root.
func Start(t *testing.T, root, kind, tenant string, at time.Time) *Destination {
	t.Helper()
	dir := t.TempDir()
	file := func(n string) string { return filepath.Join(dir, n) }
	d := &Destination{Kind: kind}
	env := []string{"MOCK_CHANNEL_CLOCK_START=" + at.UTC().Format(time.RFC3339), "MOCK_CHANNEL_REPLAY_WINDOW_SECONDS=300", "MOCK_CHANNEL_LOG_FILE=" + file("log"), "MOCK_CHANNEL_CHANNEL_ID=CSYNTHETIC",
		"MOCK_CHANNEL_NOT_JOINED_ID=CNOTJOINED", "MOCK_CHANNEL_TEAM_ID=TSYNTHETIC", "MOCK_CHANNEL_SYSTEM=synthetic-desk", "MOCK_CHANNEL_TENANT=desk-one"}
	for _, n := range []string{"POST_TOKEN", "READ_TOKEN", "HOOK_SECRET", "RECEIPT_SECRET", "STATUS_TOKEN", "BENCH_CREDENTIAL"} {
		d.secret = "SYNTHETIC-" + strings.ToLower(n)
		if err := os.WriteFile(file(n), []byte(d.secret+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		env = append(env, "MOCK_CHANNEL_"+n+"_FILE="+file(n))
	}
	runtime, bench := free(t), free(t)
	d.bench = "http://" + bench
	cmd := exec.Command(binary(t, root))
	cmd.Env = append(env, "MOCK_CHANNEL_ADDR="+runtime, "MOCK_CHANNEL_BENCH_ADDR="+bench)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ready(t, runtime)
	shared := func(base string, own map[string]any) json.RawMessage {
		own["base_url"], own["host"], own["synthetic"], own["timeout_ms"], own["max_answer_bytes"] = "http://"+runtime+base, runtime, true, 5000, 1<<20
		raw, err := json.Marshal(own)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	faces := map[string]json.RawMessage{
		"hook": shared("/hook/v1", map[string]any{"system": "synthetic-desk", "account": "desk-one", "signing_secret_file": file("HOOK_SECRET"), "receipt_secret_file": file("RECEIPT_SECRET"),
			"status_token_file": file("STATUS_TOKEN"), "absence": false}),
		"chat": shared("/api", map[string]any{"team": "TSYNTHETIC", "channel": "CSYNTHETIC", "bot_id": "BSYNTHPOST", "bot_user": "USYNTHPOST", "post_token_file": file("POST_TOKEN"),
			"read_token_file": file("READ_TOKEN"), "page_limit": 100, "max_pages": 10, "lookback_seconds": 86400}),
	}
	for face, config := range faces { // a kind takes its own closed configuration and no other: that tells which face is its own, with no name of a kind here
		if c, err := handoffsource.Builders()[kind](config, contracts.CommonV1TenantId(tenant), clock.NewManual(at)); err == nil && c != nil {
			d.face, d.Config = face, config
		}
	}
	if d.face == "" {
		t.Fatalf("the simulator has no face for %q", kind)
	}
	return d
}

func binary(t *testing.T, root string) string {
	t.Helper()
	built.once.Do(func() {
		dir, err := os.MkdirTemp("", "mock-channel-")
		if err != nil {
			built.err = err
			return
		}
		built.path = filepath.Join(dir, "mock-channel")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", built.path, "./cmd/mock-channel")
		cmd.Dir = filepath.Join(root, "synthetic", "mock_channel")
		if out, err := cmd.CombinedOutput(); err != nil {
			built.err = errors.New(err.Error() + ": " + string(out))
		}
	})
	if built.err != nil {
		t.Fatal(built.err)
	}
	return built.path
}

func ready(t *testing.T, addr string) {
	t.Helper()
	for range 200 {
		if res, err := http.Get("http://" + addr + "/healthz"); err == nil {
			_ = res.Body.Close()
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("the simulator did not start")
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

// LoseReply makes the next delivery of the handoff arrive with its answer lost.
func (d *Destination) LoseReply(handoffRef string) error {
	return d.arm("commit_then_drop", handoffRef)
}

// Vanish makes the next delivery of the handoff answered with a success and not kept.
func (d *Destination) Vanish(handoffRef string) error { return d.arm("lying_ack", handoffRef) }

func (d *Destination) arm(kind, match string) error {
	return d.control("POST", "/control/v1/faults", map[string]any{"fault_id": kind, "kind": kind, "face": d.face, "match": match, "count": 1, "params": map[string]string{}}, nil)
}

// Arrived is the text of every message the target holds, by its own log.
func (d *Destination) Arrived() ([]string, error) {
	var v struct {
		Arrivals []json.RawMessage
	}
	if err := d.control("GET", "/truth/v1/log", nil, &v); err != nil {
		return nil, err
	}
	out := make([]string, len(v.Arrivals))
	for i, a := range v.Arrivals {
		out[i] = string(a)
	}
	return out, nil
}

// control calls the bench listener with the bench credential, which no connector has.
func (d *Destination) control(method, path string, body, into any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, d.bench+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+d.secret)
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
