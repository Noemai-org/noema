package exposure_test

// SoT 51, A1113 (INV-11, AGENT-19, AGENT-22): each power writes only its own tables and the powers meet only in the Record and in contracts. trust/exposure imports no Outcome or Execution package,
// no Temporal client and no provider SDK; the Outcome events it acts on come from the Record, through chain rows. SYNTHETIC.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// A1113, A1129 (SR's condition): Trust reads Outcome's events from the Record and never an Outcome table. No SQL string of the package names `incident` or `post_remedy_watch` (or any table
// Outcome owns) as a table, and the package holds no grant or privilege on one.
func TestTheExposurePackageNamesNoOutcomeTableInItsSQL(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	table := regexp.MustCompile("(?i)\\b(from|join|into|update|table)\\s+(public\\.)?(incident|post_remedy_watch|outcome_[a-z_]+|execution_receipt|effect_finding)\\b")
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(src, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			checked++
			if m := table.FindString(s); m != "" {
				t.Errorf("%s holds the SQL %q: Trust reads the incident and the watch from the Record, never from an Outcome table (A1113, A1129)", f, m)
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no string literal checked")
	}
}

// A1130: nothing reserves from Execution. The reservation is Trust's, in the transaction in which it issues the grant; Execution's spend code holds no call of the meter's functions and no read of its tables.
func TestNothingInExecutionCallsTheMeter(t *testing.T) {
	root := filepath.Join("..", "..", "execution")
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for _, bad := range []string{"exposure_reserve", "exposure_release", "exposure_record", "exposure_entry", "exposure_excess", "trust/exposure"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s names %q: the meter is Trust's (A1130, BD-05)", path, bad)
			}
		}
		return nil
	})
	if err != nil || checked == 0 {
		t.Fatalf("walked %d files: %v", checked, err)
	}
}
