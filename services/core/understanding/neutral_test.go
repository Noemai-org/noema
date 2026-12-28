package understanding_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// N18, INV-14, AGENT-04 (A879, A880): the gate names no currency. The unit of a Quantity slot is a currency the money contract defines (money.v1, whose list is compared with
// contracts/currencies.json by the drift guard) or a pack unit; the gate asks the contract, it does not carry a code. The source is read without its comments, because a literal is the thing refused.
func TestTheGateNamesNoCurrencyInItsCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "NGN") {
				t.Errorf("%s: a currency code is named in code: %s", fset.Position(lit.Pos()), lit.Value)
			}
			return true
		})
	}
}
