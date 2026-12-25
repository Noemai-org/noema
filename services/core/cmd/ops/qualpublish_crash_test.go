package main

// SEC-21 qualsig (A2225; A2010; REQ-SEC-005, REQ-OPS-006; INV-29; SYNTHETIC keys, AGENT-25): a crash at any step of publishing the public key must not leave a file the next start refuses and the core
// cannot read. The test stops the process at each step the publisher reports (a panic stands for the crash: nothing after it runs and nothing is cleaned up), then starts again over what is left.

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

type crashed struct{ step string }

func recordSteps(t *testing.T, dir string, pub []byte) []string {
	t.Helper()
	var steps []string
	publishStep = func(s string) { steps = append(steps, s) }
	defer func() { publishStep = func(string) {} }()
	if err := publishPublicKey(dir, "qualification.ed25519.1", pub); err != nil {
		t.Fatal(err)
	}
	return steps
}

func publishUntilCrash(dir string, pub []byte, at string) {
	publishStep = func(s string) {
		if s == at {
			panic(crashed{s})
		}
	}
	defer func() {
		publishStep = func(string) {}
		_ = recover()
	}()
	_ = publishPublicKey(dir, "qualification.ed25519.1", pub)
}

func TestACrashAtAnyStepOfPublishingLeavesNothingTheNextStartRefuses(t *testing.T) { // A2225
	pub := make([]byte, 32)
	pub[0] = 7
	want := hex.EncodeToString(pub) + "\n"
	steps := recordSteps(t, t.TempDir(), pub)
	if len(steps) < 2 {
		t.Fatalf("the publisher reports %v: a crash cannot be placed at each step", steps)
	}
	for _, step := range steps {
		t.Run(step, func(t *testing.T) {
			dir := t.TempDir()
			publishUntilCrash(dir, pub, step)
			// what a crash left: either no public key file or the whole one, never part of one
			if got, err := os.ReadFile(filepath.Join(dir, "qualification.ed25519.1.pub")); err == nil && string(got) != want {
				t.Fatalf("a crash after %q left a public key file holding %q", step, got)
			}
			if err := publishPublicKey(dir, "qualification.ed25519.1", pub); err != nil {
				t.Fatalf("the next start after a crash at %q is refused: %v", step, err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "qualification.ed25519.1.pub"))
			if err != nil || string(got) != want {
				t.Fatalf("after the next start the file holds %q (%v)", got, err)
			}
			if info, err := os.Stat(filepath.Join(dir, "qualification.ed25519.1.pub")); err != nil || info.Mode().Perm() != 0o444 {
				t.Errorf("mode %v (%v); want 0444", info.Mode().Perm(), err)
			}
			// nothing else is left that the core's reader would refuse: the directory reads back
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".key") || (strings.HasSuffix(e.Name(), ".pub") && e.Name() != "qualification.ed25519.1.pub") {
					t.Errorf("a stray %q is left in the public directory", e.Name())
				}
			}
			if _, err := keydir.Load("qualification", dir, keydir.Options{MaxActive: 1}); err != nil {
				t.Errorf("the core's reader refuses the directory after a crash at %q: %v", step, err)
			}
		})
	}
}
