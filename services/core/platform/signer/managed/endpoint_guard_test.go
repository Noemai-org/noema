package managed

// SEC-24 step 4 (A2015; INV-29): the endpoint of a managed signer is derived from the region and nothing else. NewForTest, which names an endpoint, is for tests: no production file may call it.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoProductionCodeNamesAnEndpoint(t *testing.T) {
	root := "../../.." // services/core
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(p), "platform/signer/managed/") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "managed.NewForTest(") || strings.Contains(string(b), "managed.NewAt(") {
			t.Errorf("%s names an endpoint of a managed signer", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
