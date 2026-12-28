package main

// SEC-21 qualsig publish (A2010; REQ-SEC-005, REQ-OPS-006; INV-29; SYNTHETIC keys, AGENT-25): when `ops publish-qualification-keys` fails, the error carries the cause (so an operator can act on it)
// and never a path, a key or a key file's content (AGENT-13). SR2 on noema#1854: qualpublish_mode.go dropped the cause.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishOnlyFailureNamesItsCauseAndNeverAPathOrAKey(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-ring-dir")
	badMode := t.TempDir()
	keyFile := filepath.Join(badMode, "qualification.ed25519.1.key")
	if err := os.WriteFile(keyFile, []byte(strings.Repeat("a1", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(keyFile, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ priv, cause string }{
		"a missing ring directory": {missing, "no such file or directory"},
		"a key file of bad mode":   {badMode, "has mode"},
	} {
		err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(c.priv, t.TempDir())).env(), &bytes.Buffer{})
		if err == nil {
			t.Fatalf("%s: exited 0", name)
		}
		if !strings.Contains(err.Error(), c.cause) {
			t.Errorf("%s: the error does not name its cause %q: %v", name, c.cause, err)
		}
		if !strings.Contains(err.Error(), EnvQualificationPublicKeyDir) {
			t.Errorf("%s: the error no longer names the setting: %v", name, err)
		}
		for _, secret := range []string{c.priv, strings.Repeat("a1", 32)} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error holds a path or key material: %v", name, err)
			}
		}
	}
}
