package web_test

// UI-08 (the Architect's ruling of 31 Dec 2026, items 6 and 18): the product name on a screen is Decurrent; the old name is the repository's and is on no screen. Every string literal of held.go is held to
// that; a wire identifier (the CSRF header) is code and is the one allowed kind. Seen failing against held.go as it was (lines 84, 257 and 260).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func TestNoSentenceOfTheHeldActionRoutesSaysTheOldName(t *testing.T) {
	old := strings.ToLower("Noe" + "ma")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "held.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT { // an import path is the repository's name, not a screen
			continue
		}
		ast.Inspect(d, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err == nil && strings.Contains(strings.ToLower(s), old) && !strings.HasPrefix(s, "X-Noema-") {
				t.Errorf("%s: a string says the old name: %q", fset.Position(lit.Pos()), s)
			}
			return true
		})
	}
}
