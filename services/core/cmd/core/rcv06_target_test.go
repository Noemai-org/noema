package main

// RCV-06, A1438: the launcher of the real synthetic target the RCV-06 rig writes to. It builds the target's own binary once per test binary, into a temporary directory (never inside the
// repository), and starts one process per test over its own migrated PostgreSQL database, with three different SYNTHETIC credentials made for the run (AGENT-25: none is a secret). Faults are
// the target's own, armed through its bench listener (AGENT-12): nothing here mocks a failure mode.

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Noemai-org/noema/services/core/platform/clock"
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

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// rcvRepoRoot is the repository root, from this package's directory.
func rcvRepoRoot() string { return filepath.Join("..", "..", "..", "..") }

// rcvTargetModule is the synthetic target module that serves the binding's write kind: the one directory under synthetic/ whose module builds a server named after the binding's target name.
func rcvTargetModule(t *testing.T, targetName string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(rcvRepoRoot(), "synthetic"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), "_"+targetName) {
			return filepath.Join(rcvRepoRoot(), "synthetic", e.Name())
		}
	}
	t.Fatalf("no synthetic module serves the target %q", targetName)
	return ""
}

// rcvBuilds holds one build per target module, so a test binary builds each target once.
var rcvBuilds struct {
	mu  sync.Mutex
	bin map[string]string
}

// rcvBuild builds the target's binary once (its module's only command), into a temporary directory.
func rcvBuild(t *testing.T, module string) string {
	t.Helper()
	rcvBuilds.mu.Lock()
	defer rcvBuilds.mu.Unlock()
	if bin := rcvBuilds.bin[module]; bin != "" {
		return bin
	}
	cmds, err := os.ReadDir(filepath.Join(module, "cmd"))
	if err != nil || len(cmds) != 1 {
		t.Fatalf("the target module has %d commands (%v); want one", len(cmds), err)
	}
	dir, err := os.MkdirTemp("", "rcv06-target-")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "target")
	build := exec.Command("go", "build", "-o", bin, "./cmd/"+cmds[0].Name())
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the target: %v: %s", err, out)
	}
	if rcvBuilds.bin == nil {
		rcvBuilds.bin = map[string]string{}
	}
	rcvBuilds.bin[module] = bin
	return bin
}

func rcvFreeAddr(t *testing.T) string {
	t.Helper()
	return rcvFreeAddrs(t, 1)[0]
}

// rcvFreeAddrs takes n loopback addresses that differ: every listener stays open until all n are read, so the operating system cannot hand the same port out twice (REL-03, noema#1987). A port
// can still be taken by another process between the close and the use; that window is the caller's.
func rcvFreeAddrs(t *testing.T, n int) []string {
	t.Helper()
	listeners := make([]net.Listener, 0, n)
	addrs := make([]string, 0, n)
	for i := 0; i < n; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, l)
		addrs = append(addrs, l.Addr().String())
	}
	for _, l := range listeners {
		_ = l.Close()
	}
	return addrs
}

// rcvTarget is one running target process: its runtime URL, the two runtime credential files the connector reads, and the bench client.
type rcvTarget struct {
	URL, ReadFile, WriteFile string
	benchURL, benchCred      string
	log                      *rcvLog
}

type rcvLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *rcvLog) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *rcvLog) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// rcvStartTarget starts the target for one tenant and waits until it answers.
func rcvStartTarget(t *testing.T, module, tenant string) *rcvTarget {
	t.Helper()
	bin := rcvBuild(t, module)
	_, dsn := testpg.NewDatabase(t) // the target's own database: Noema never reads it
	dir := t.TempDir()
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tag := strings.ToLower(strings.NewReplacer("/", "", "_", "").Replace(t.Name()))
	if len(tag) > 24 {
		tag = tag[len(tag)-24:]
	}
	tg := &rcvTarget{ReadFile: write("read", "synthetic-read-"+tag), WriteFile: write("write", "synthetic-write-"+tag), benchCred: "synthetic-bench-" + tag, log: &rcvLog{}}
	benchFile := write("bench", tg.benchCred)
	dsnFile := write("dsn", dsn)
	pair := rcvFreeAddrs(t, 2)
	runtime, bench := pair[0], pair[1]
	tg.URL, tg.benchURL = "http://"+runtime, "http://"+bench
	prefix := strings.ToUpper(strings.TrimPrefix(filepath.Base(module), "mock_"))
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"MOCK_"+prefix+"_READ_CREDENTIAL_FILE="+tg.ReadFile, "MOCK_"+prefix+"_WRITE_CREDENTIAL_FILE="+tg.WriteFile, "MOCK_"+prefix+"_BENCH_CREDENTIAL_FILE="+benchFile,
		"MOCK_"+prefix+"_DSN_FILE="+dsnFile, "MOCK_"+prefix+"_TENANT_ID="+tenant, "MOCK_"+prefix+"_ADDR="+runtime, "MOCK_"+prefix+"_BENCH_ADDR="+bench)
	cmd.Stdout, cmd.Stderr = tg.log, tg.log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	deadline := clock.System{}.Now().Add(60 * time.Second)
	for {
		resp, err := http.Get(tg.URL + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == 200 {
				return tg
			}
		}
		if (clock.System{}).Now().After(deadline) {
			t.Fatalf("the target did not start: %s", tg.log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (tg *rcvTarget) bench(t *testing.T, method, path string, body any) map[string]any {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, tg.benchURL+path, r)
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
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("bench %s %s: %d %s", method, path, resp.StatusCode, raw)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("bench %s: %v", path, err)
	}
	return out
}

// arm arms one of the target's own faults on the subject (AGENT-12).
func (tg *rcvTarget) arm(t *testing.T, id, kind, ref string, params map[string]int64) {
	t.Helper()
	if params == nil {
		params = map[string]int64{}
	}
	tg.bench(t, http.MethodPost, "/control/v1/faults", map[string]any{"fault_id": id, "kind": kind, "match": map[string]string{"ref": ref, "operation": "apply"}, "params": params, "count": 1})
}

// effects is the number of effects the target holds: its own truth, never Noema's view of it.
func (tg *rcvTarget) effects(t *testing.T) int {
	t.Helper()
	e, _ := tg.bench(t, http.MethodGet, "/truth/v1/state", nil)["effects"].([]any)
	return len(e)
}
