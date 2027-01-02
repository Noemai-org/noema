package holds_test

// TRU-14 (R35 of 2 Jan 2027; REQ-TRU-010, REQ-AUD-001; INV-03): every writer of a non-terminal hold event calls CheckEvent before it appends. A terminal event (HOLD_RELEASED, HOLD_REFUSED,
// HOLD_EXPIRED) is always admitted and needs no check. The test reads the Go source of the core, so a new writer that skips the cap fails here, not in production.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/hold"
)

var holdEventTypes = map[string]bool{"ACTION_HELD": true, "HOLD_RELEASED": true, "HOLD_REFUSED": true, "HOLD_EXPIRED": true}

// uncheckedWriters returns "file: function" for each function that builds a chain.Event of a non-terminal hold type with no call to CheckEvent earlier in the same function.
func uncheckedWriters(t *testing.T, files map[string][]byte) []string {
	t.Helper()
	var out []string
	fset := token.NewFileSet()
	for name, src := range files {
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var checks []token.Pos
			var writes []token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "CheckEvent" {
						checks = append(checks, x.Pos())
					}
				case *ast.CompositeLit:
					sel, ok := x.Type.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "Event" {
						return true
					}
					for _, e := range x.Elts {
						kv, ok := e.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "EventType" {
							continue
						}
						if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							if v, err := strconv.Unquote(lit.Value); err == nil && holdEventTypes[v] && !hold.Terminal(v) {
								writes = append(writes, x.Pos())
							}
						}
					}
				}
				return true
			})
			for _, w := range writes {
				before := false
				for _, c := range checks {
					if c < w {
						before = true
					}
				}
				if !before {
					out = append(out, name+": "+fn.Name.Name)
				}
			}
		}
	}
	return out
}

func TestTheStructuralCheckFlagsAWriterThatSkipsTheCap(t *testing.T) {
	bad, _ := os.ReadFile("testdata/bad.txt")
	good, _ := os.ReadFile("testdata/good.txt")
	if got := uncheckedWriters(t, map[string][]byte{"bad.go": bad}); len(got) != 1 {
		t.Errorf("the bad writer was not flagged: %v", got)
	}
	if got := uncheckedWriters(t, map[string][]byte{"good.go": good}); len(got) != 0 {
		t.Errorf("the good writers were flagged: %v", got)
	}
}

func TestNoNonTerminalHoldWriterAppendsWithoutCheckEvent(t *testing.T) {
	root := "../../../.." // services/core
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[p] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 100 {
		t.Fatalf("read %d files: the walk does not reach the core", len(files))
	}
	if got := uncheckedWriters(t, files); len(got) != 0 {
		t.Errorf("a non-terminal hold event is appended with no CheckEvent before it (R35): %v", got)
	}
}
