package replay

// REC-11 (N7), INV-03, INV-17, INV-22: the library has no way to write. Its imports are an allowlist; a writer, a database driver, the outbox, the publication
// store or the Record's appender cannot be imported without this test failing. (A guard, not a behaviour: it passes while the package is a stub.)

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var allowed = map[string]bool{
	"context": true, "errors": true, "fmt": true, "sort": true, "slices": true, "strings": true, "encoding/json": true,
	"github.com/Noemai-org/noema/services/core/trust/intake":         true,
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters": true,
	"github.com/Noemai-org/noema/services/core/trust/decide":         true,
	"github.com/Noemai-org/noema/services/core/trust/policy":         true,
	"github.com/Noemai-org/noema/services/core/trust/policystore":    true,
	"github.com/Noemai-org/noema/services/core/record/chain":         false,
}

func TestThePackageImportsNoWriter(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no files: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !allowed[path] {
				t.Errorf("%s imports %s, which is not on the read-only allowlist", f, path)
			}
		}
	}
}
