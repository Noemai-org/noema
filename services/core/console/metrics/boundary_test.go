package metrics_test

// UI-08 CONSOLE-5 (A1904, INV-01): analytics is read-only and can never influence a Trust decision. The CI rule: no package of trust, execution, outcome or record imports the console (console/** or cmd/console),
// and the counting package imports nothing of them. The imports are read from the source with the Go parser, so a test file cannot hide one and no build tag does.

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func importsOf(t *testing.T, root string, includeTests bool) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || (!includeTests && strings.HasSuffix(path, "_test.go")) {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		for _, im := range f.Imports {
			out[path] = append(out[path], strings.Trim(im.Path.Value, `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTrustExecutionOutcomeAndRecordNeverImportTheConsole(t *testing.T) {
	const mod = "github.com/Noemai-org/noema/services/core/"
	checked := 0
	for _, root := range []string{"trust", "execution", "outcome", "record"} {
		for file, imps := range importsOf(t, filepath.Join("..", "..", root), true) {
			checked++
			for _, im := range imps {
				if strings.HasPrefix(im, mod+"console") || strings.HasPrefix(im, mod+"cmd/console") {
					t.Errorf("%s imports %s: analytics may never influence a decision (A1904)", file, im)
				}
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d files were read: the rule would pass by reading nothing", checked)
	}
}

func TestTheCountingPackageImportsNothingOfTheFourPowersTheRecordOrAnAdapter(t *testing.T) {
	const mod = "github.com/Noemai-org/noema/services/core/"
	allowed := map[string]bool{mod + "console/read": true}
	n := 0
	for file, imps := range importsOf(t, ".", false) {
		n++
		for _, im := range imps {
			if strings.HasPrefix(im, mod) && !allowed[im] {
				t.Errorf("%s imports %s", file, im)
			}
			for _, banned := range []string{"/trust", "/execution", "/outcome", "/record", "/adapters", "/providers", "/orchestrator", "database/sql", "pgx"} {
				if strings.Contains(im, banned) {
					t.Errorf("%s imports %s", file, im)
				}
			}
		}
	}
	if n < 5 {
		t.Fatalf("read %d files", n)
	}
}
