package accounts_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/Noemai-org/noema/services/core/"

func importsOf(t *testing.T, root string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, perr := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			out[p] = append(out[p], strings.Trim(imp.Path.Value, `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// BD-05, AGENT-22, SoT 51: the accounts service asserts who a person is. It imports no power, so it cannot approve, decide or mint a grant.
func TestAccountsImportsNoPower(t *testing.T) {
	for file, imps := range importsOf(t, ".") {
		for _, imp := range imps {
			for _, banned := range []string{"trust", "execution", "outcome", "record", "evidence", "orchestrator"} {
				if strings.HasPrefix(imp, module+banned) {
					t.Errorf("%s imports %s", file, imp)
				}
			}
		}
	}
}

// SoT 47.4: the trust package never loads the accounts key and Trust never imports the accounts service.
func TestNoPowerImportsAccounts(t *testing.T) {
	for _, dir := range []string{"../trust", "../execution", "../outcome"} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for file, imps := range importsOf(t, dir) {
			for _, imp := range imps {
				if strings.HasPrefix(imp, module+"accounts") {
					t.Errorf("%s imports %s", file, imp)
				}
			}
		}
	}
}

// TEN-05, INV-21: the simulated clock and a fixed-seed key are built only in test files, so nothing in production can import them.
func TestNoTestDoubleInProductionFiles(t *testing.T) {
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		src, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		for _, banned := range []string{"clock.NewManual", "clock.Manual", "NewKeyFromSeed"} {
			if strings.Contains(string(src), banned) {
				t.Errorf("%s uses %s", p, banned)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
