package handoffconn_test

// EXE-18 (INV-14; A1870): the core names no kind of connector and imports no adapter, and the shared table is test support only. SYNTHETIC.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const module = `"github.com/Noemai-org/noema/services/core/`

func TestThePackageImportsNoAdapterAndNothingButTestsImportsTheTable(t *testing.T) {
	seen := 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		seen++
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		own := strings.HasPrefix(filepath.ToSlash(p), "../handoffconn/") || strings.Contains(filepath.ToSlash(p), "execution/handoffconn/")
		if strings.Contains(string(raw), module+`execution/handoffconn/handofftest"`) {
			t.Errorf("%s imports the test table", p)
		}
		if own && strings.Contains(string(raw), module+"adapters") {
			t.Errorf("%s imports an adapter", p)
		}
		return nil
	})
	if err != nil || seen < 100 {
		t.Fatalf("the walk read %d files: %v", seen, err)
	}
}
