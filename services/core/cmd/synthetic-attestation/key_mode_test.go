package main

// A2105 (SYNTHETIC test equipment; INV-29, AGENT-13): the tool signs only with a private key file that no other user can read. SR on noema#1864: `readKey` did not refuse a group- or world-readable file.

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestAKeyFileOthersCanReadIsRefused(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644, 0o660, 0o666, 0o610} {
		dir := keyDir(t)
		if err := os.Chmod(filepath.Join(dir, privateFile), mode); err != nil {
			t.Fatal(err)
		}
		var out, notice bytes.Buffer
		if err := run(args(dir, nil), &out, &notice, clock.NewManual(epoch)); err == nil {
			t.Errorf("a key file of mode %v signed a pass", mode)
		}
		if out.Len() != 0 {
			t.Errorf("mode %v: a pass was written before the refusal", mode)
		}
	}
}

func TestAKeyFileOnlyItsOwnerCanReadStillSigns(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o400} {
		dir := keyDir(t)
		if err := os.Chmod(filepath.Join(dir, privateFile), mode); err != nil {
			t.Fatal(err)
		}
		var out, notice bytes.Buffer
		if err := run(args(dir, nil), &out, &notice, clock.NewManual(epoch)); err != nil {
			t.Errorf("a key file of mode %v is refused: %v", mode, err)
		}
	}
}
