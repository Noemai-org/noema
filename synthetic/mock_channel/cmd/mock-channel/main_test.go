package main

// CON-14 (AGENTS section 10): the binary starts only with every credential, each different, and a replay window; and the two listeners are separate. SYNTHETIC.

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func addr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func settings(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	env := map[string]string{"MOCK_CHANNEL_CLOCK_START": "2026-12-24T09:00:00Z", "MOCK_CHANNEL_REPLAY_WINDOW_SECONDS": "300", "MOCK_CHANNEL_LOG_FILE": filepath.Join(dir, "log"), "MOCK_CHANNEL_CHANNEL_ID": "CSYNTH",
		"MOCK_CHANNEL_TEAM_ID": "TSYNTH", "MOCK_CHANNEL_SYSTEM": "synthetic-desk", "MOCK_CHANNEL_TENANT": "tenant-one", "MOCK_CHANNEL_ADDR": addr(t), "MOCK_CHANNEL_BENCH_ADDR": addr(t)}
	for _, n := range []string{"POST_TOKEN", "READ_TOKEN", "HOOK_SECRET", "RECEIPT_SECRET", "STATUS_TOKEN", "BENCH_CREDENTIAL"} {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("SYNTHETIC-"+n), 0o600); err != nil {
			t.Fatal(err)
		}
		env["MOCK_CHANNEL_"+n+"_FILE"] = p
	}
	return env
}

// command runs the binary with a deadline, so a service that starts when it must not fails the test instead of blocking it.
func command(t *testing.T, binary string, env map[string]string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	c := exec.CommandContext(ctx, binary)
	c.Env = []string{}
	for k, v := range env {
		c.Env = append(c.Env, k+"="+v)
	}
	return c
}

func TestTheServiceStartsOnlyWithEverySettingAndKeepsTheListenersApart(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "mock-channel")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	full := settings(t)
	for name := range full {
		env := map[string]string{}
		for k, v := range full {
			env[k] = v
		}
		delete(env, name)
		if out, err := command(t, binary, env).CombinedOutput(); err == nil || !strings.Contains(string(out), "MOCK_CHANNEL_") {
			t.Errorf("it started without %s: %s", name, out)
		}
	}
	same := settings(t)
	same["MOCK_CHANNEL_READ_TOKEN_FILE"] = same["MOCK_CHANNEL_POST_TOKEN_FILE"]
	if out, err := command(t, binary, same).CombinedOutput(); err == nil || !strings.Contains(string(out), "must differ") || strings.Contains(string(out), "SYNTHETIC-") {
		t.Errorf("two credentials that are the same: %v %s", err, out)
	}
	c := command(t, binary, full)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	get := func(base, path string) int {
		for range 100 {
			if res, err := http.Get("http://" + base + path); err == nil {
				res.Body.Close()
				if res.Header.Get("X-Mock-Channel-Synthetic") != "true" {
					t.Errorf("%s is not labelled", path)
				}
				return res.StatusCode
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("it did not start")
		return 0
	}
	if get(full["MOCK_CHANNEL_ADDR"], "/healthz") != 200 || get(full["MOCK_CHANNEL_ADDR"], "/truth/v1/log") != 404 || get(full["MOCK_CHANNEL_BENCH_ADDR"], "/truth/v1/log") != 401 {
		t.Error("the runtime listener carries the truth, or the bench listener answers without its credential")
	}
}

// EL's P2 on noema#1701 (A1310, AGENT-13): a refusal to start logs a fixed phrase and the names of settings, never the text of an error, which can carry a setting's value or a path.
func TestARefusalToStartLogsNoErrorTextAndNoValue(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "mock-channel")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for name, change := range map[string]map[string]string{
		"a clock start that is not a time":     {"MOCK_CHANNEL_CLOCK_START": "CANARY-not-a-time"},
		"a log file that cannot be opened":     {"MOCK_CHANNEL_LOG_FILE": "/CANARY-no-such-dir/deeper/log"},
		"a replay window that is not a number": {"MOCK_CHANNEL_REPLAY_WINDOW_SECONDS": "CANARY-seconds"},
	} {
		env := settings(t)
		for k, v := range change {
			env[k] = v
		}
		out, err := command(t, binary, env).CombinedOutput()
		if err == nil {
			t.Errorf("%s: it started: %s", name, out)
			continue
		}
		if strings.Contains(string(out), "CANARY") || strings.Contains(string(out), "error=") {
			t.Errorf("%s: the refusal carries error text or a value: %s", name, out)
		}
		if !strings.Contains(string(out), "MOCK_CHANNEL_") {
			t.Errorf("%s: the refusal names no setting: %s", name, out)
		}
	}
}
