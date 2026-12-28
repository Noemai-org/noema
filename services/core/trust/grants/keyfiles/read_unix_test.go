//go:build unix

package keyfiles_test

// SEC-09 (SR), REQ-SEC-005, INV-29: the checked reader on real files (the HMAC loader that these tests first covered is gone, SEC-20). The files are made by the test, owned by the test's user; the values are SYNTHETIC.

import (
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, dir, name, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}
