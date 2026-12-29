package main

// SEC-21 qualsig publish (A2010; REQ-SEC-005; INV-29; SYNTHETIC keys, AGENT-25): the real `main`, run as a process, takes `publish-qualification-keys` from its command line, publishes and EXITS 0 with
// no listener and no other setting; a refusal exits 1 and an unknown argument never starts the listener. The test binary re-runs itself as ops (the standard library's own pattern), so no
// build step and no new tool is needed.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const asMainMarker = "NOEMA_OPS_TEST_RUNS_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(asMainMarker) == "1" {
		main()
		return
	}
	testpg.Main(m) // the shared test server of the tests that need a database; it runs the tests and exits
}

// runAsOps runs main in a child process with exactly the given environment and arguments and returns its exit code and output. A child that does not exit within the limit is a failure: the one-shot
// must return.
func runAsOps(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = []string{asMainMarker + "=1"}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("ops %v did not exit within 30 seconds (a one-shot must return)", args)
	}
	if err == nil {
		return 0, so.String(), se.String()
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), so.String(), se.String()
	}
	t.Fatalf("ops %v: %v", args, err)
	return -1, "", ""
}

func TestTheOpsProcessPublishesFromItsCommandLineAndExitsZero(t *testing.T) { // A2010
	priv, pub := provKeys(t), t.TempDir()
	code, so, se := runAsOps(t, publishSettings(priv, pub), publishCommand)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	if strings.Contains(strings.ToLower(so+se), "listening") {
		t.Errorf("the process says it listens: %q %q", so, se)
	}
	got, err := os.ReadFile(filepath.Join(pub, "qualification.ed25519.1.pub"))
	if err != nil || string(got) != wantPub(t, priv, "qualification.ed25519.1") {
		t.Fatalf("the public file is %q (%v)", got, err)
	}
	if code, _, _ := runAsOps(t, publishSettings(priv, pub), publishCommand); code != 0 { // the stack brought up again
		t.Errorf("the second run exits %d", code)
	}
}

func TestTheOpsProcessExitsOneOnARefusalAndNeverServesOnAnUnknownArgument(t *testing.T) { // A2010
	priv, pub := provKeys(t), t.TempDir()
	if code, _, _ := runAsOps(t, publishSettings(filepath.Join(t.TempDir(), "missing"), pub), publishCommand); code != 1 {
		t.Errorf("a missing ring exits %d, not 1", code)
	}
	if code, _, _ := runAsOps(t, map[string]string{}, publishCommand); code != 1 {
		t.Errorf("no settings exits %d, not 1", code)
	}
	if code, _, _ := runAsOps(t, publishSettings(priv, pub), "publish-qualification-key"); code != 1 {
		t.Errorf("an unknown argument exits %d, not 1", code)
	}
	if entries, _ := os.ReadDir(pub); len(entries) != 0 {
		t.Errorf("%d files were published by refusals", len(entries))
	}
}
