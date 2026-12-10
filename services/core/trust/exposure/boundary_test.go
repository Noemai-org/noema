package exposure_test

// SoT 51, A1113 (INV-11, AGENT-19, AGENT-22): each power writes only its own tables and the powers meet only in the Record and in contracts. trust/exposure imports no Outcome or Execution package,
// no Temporal client and no provider SDK; the Outcome events it acts on come from the Record, through chain rows. SYNTHETIC.

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheExposurePackageImportsNoOutcomeOrExecutionPackage(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no files: %v", err)
	}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range src.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range []string{"/outcome", "/execution", "go.temporal.io", "/orchestrator", "/workflows"} {
				if strings.Contains(path, bad) {
					t.Errorf("%s imports %s: Trust reads Outcome's events from the Record and nothing else of Outcome or Execution", f, path)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no non-test file to check")
	}
}

// A1113: the package holds no SQL that writes a table of another power: the only writers of the meter are the three functions of migration 0063, and the only reads are of the meter's own tables.
func TestTheExposurePackageWritesOnlyThroughTheMeterFunctions(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.ToUpper(string(b))
		for _, bad := range []string{"INSERT INTO", "UPDATE ", "DELETE FROM", "TRUNCATE"} {
			if strings.Contains(up, bad) {
				t.Errorf("%s holds %q: the meter is written only through exposure_reserve, exposure_release and exposure_record_late", f, bad)
			}
		}
	}
}
