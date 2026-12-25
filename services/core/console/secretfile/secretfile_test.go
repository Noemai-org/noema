package secretfile_test

// UI-08 slice 1 (REQ-SEC-001; INV-29; the cmd/ops rule): a secret file is a regular file, not a link, owned by the process's user, mode 0400, and bounded; the error never holds its content or
// its path. A public file (the identity provider's keys, the group map) is a regular file that nobody else may write.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/secretfile"
)

func write(t *testing.T, dir, name string, mode os.FileMode, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestASecretFileIsRead(t *testing.T) {
	dir := t.TempDir()
	got, err := secretfile.ReadSecret(write(t, dir, "s", 0o400, "synthetic-secret"), 64)
	if err != nil || string(got) != "synthetic-secret" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestASecretFileThatIsNotStrictlyOwnerReadOnlyIsRefused(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []os.FileMode{0o600, 0o440, 0o404, 0o444, 0o640, 0o200, 0o000, 0o700} {
		if _, err := secretfile.ReadSecret(write(t, dir, "m"+mode.String(), mode, "x"), 64); err == nil {
			t.Errorf("mode %v accepted", mode)
		}
	}
}

func TestALinkADirectoryAPipeAndAMissingFileAreRefused(t *testing.T) {
	dir := t.TempDir()
	target := write(t, dir, "t", 0o400, "x")
	link := filepath.Join(dir, "l")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "f")
	if err := syscall.Mkfifo(fifo, 0o400); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"symlink": link, "directory": dir, "fifo": fifo, "missing": filepath.Join(dir, "none"), "empty path": ""} {
		if _, err := secretfile.ReadSecret(p, 64); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestASecretFileOverTheLimitIsRefusedAndAnErrorHoldsNothing(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "big", 0o400, strings.Repeat("S", 65))
	_, err := secretfile.ReadSecret(p, 64)
	if err == nil {
		t.Fatal("accepted")
	}
	if strings.Contains(err.Error(), "SSSS") || strings.Contains(err.Error(), dir) {
		t.Fatalf("the error holds the content or the path: %v", err)
	}
	if _, err := secretfile.ReadSecret(p, 0); err == nil {
		t.Error("a zero limit accepted")
	}
	if got, err := secretfile.ReadSecret(write(t, dir, "empty", 0o400, ""), 64); err == nil {
		t.Errorf("an empty secret accepted: %q", got)
	}
}

func TestAPublicFileIsRegularBoundedAndNotWritableByOthers(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []os.FileMode{0o400, 0o440, 0o444, 0o600, 0o644} {
		if _, err := secretfile.ReadPublic(write(t, dir, "p"+mode.String(), mode, "{}"), 64); err != nil {
			t.Errorf("mode %v refused: %v", mode, err)
		}
	}
	for _, mode := range []os.FileMode{0o660, 0o606, 0o666, 0o664} {
		if _, err := secretfile.ReadPublic(write(t, dir, "w"+mode.String(), mode, "{}"), 64); err == nil {
			t.Errorf("a file writable by others (%v) accepted", mode)
		}
	}
	if _, err := secretfile.ReadPublic(write(t, dir, "big", 0o400, strings.Repeat("x", 65)), 64); err == nil {
		t.Error("an oversize public file accepted")
	}
	link := filepath.Join(dir, "pl")
	_ = os.Symlink(filepath.Join(dir, "big"), link)
	if _, err := secretfile.ReadPublic(link, 1024); err == nil {
		t.Error("a link accepted")
	}
}
