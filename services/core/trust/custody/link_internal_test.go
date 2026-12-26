package custody

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// SEC-20c. REQ-SEC-005, INV-03, INV-29 (SoT §47.4). SYNTHETIC keys. The property "a public key file is linked, never replaced" is pinned without goroutines: the race window of publish
// (the name is free at the check, taken at the link) is driven by creating the destination first and calling the link step directly. Hand mutant 15 (os.Remove(path) before os.Link) fails
// both tests every time.

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func TestPutInPlaceNeverReplacesAFileHoldingAnotherKey(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "trust.ed25519.1.pub")
	writeFile(t, dest, "aaaa\n", 0o444) // the file another start put in place: key A
	before, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".publish-b")
	writeFile(t, tmp, "bbbb\n", 0o444) // our finished temporary file: key B
	if err := putInPlace(tmp, dest, "trust.ed25519.1", "bbbb\n"); err == nil {
		t.Fatal("a public file holding another key was accepted")
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, []byte("aaaa\n")) {
		t.Fatalf("the public file changed: %q %v", got, err)
	}
	after, err := os.Stat(dest)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("the public file was replaced by a new file")
	}
}

func TestPutInPlaceAcceptsTheSameKeyWithoutReplacingTheFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "trust.ed25519.1.pub")
	writeFile(t, dest, "aaaa\n", 0o444)
	before, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".publish-a")
	writeFile(t, tmp, "aaaa\n", 0o444)
	if err := putInPlace(tmp, dest, "trust.ed25519.1", "aaaa\n"); err != nil {
		t.Fatalf("the same key was refused: %v", err)
	}
	after, err := os.Stat(dest)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("the public file was replaced by a new file")
	}
}

func TestPutInPlaceLinksIntoAFreeName(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "trust.ed25519.1.pub")
	tmp := filepath.Join(dir, ".publish-a")
	writeFile(t, tmp, "aaaa\n", 0o444)
	if err := putInPlace(tmp, dest, "trust.ed25519.1", "aaaa\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "aaaa\n" {
		t.Fatalf("not put in place: %q %v", got, err)
	}
}
