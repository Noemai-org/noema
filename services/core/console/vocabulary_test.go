package console_test

// UI-08 (REQ-UI-003; the Architect's rulings of 1 Jan 2027): a person reads these words on a console screen, and the screen says Decurrent, never Noema. Every string a console package
// can put on a screen is checked: a wire identifier (a header name such as X-Noema-CSRF, an import or module path) keeps the name, because it is never shown.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNoConsoleStringSaysNoema(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if imp, ok := n.(*ast.ImportSpec); ok {
				_ = imp
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || !strings.Contains(strings.ToLower(s), "noema") {
				return true
			}
			switch {
			case strings.HasPrefix(s, "X-Noema-"), strings.Contains(s, "Noemai-org"), strings.Contains(s, "noema-"), strings.HasPrefix(s, "NOEMA_"), strings.HasPrefix(s, "__Host-noema_"), strings.HasPrefix(s, "noema.console."):
				return true
			}
			t.Errorf("%s: the string %q would name Noema to a person; say Decurrent", fset.Position(lit.Pos()), s)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
