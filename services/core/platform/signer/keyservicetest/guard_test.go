package keyservicetest

// SEC-24 (INV-29; design note §6): the double is for tests. No non-test file anywhere in the core may import it, so it cannot be linked into a core binary, and the key-service credentials of the
// double (derived from a label, meaningless anywhere else) cannot reach production.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoProductionFileImportsTheDouble(t *testing.T) {
	err := filepath.WalkDir("../../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(filepath.ToSlash(p), "platform/signer/keyservicetest/") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "platform/signer/keyservicetest\"") {
			t.Errorf("%s imports the key-service double", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
