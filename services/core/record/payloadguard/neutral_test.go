package payloadguard_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// N18, INV-14, AGENT-04 (ruling A879, A880): the guard names no currency. A money string is any three capital letters, a space and an amount (moneyShape); the code that cuts the prefix off derives
// its length from that shape and does not name a currency. This reads the package's own source, comment-free, because a literal is the thing being refused.
func TestNoCurrencyCodeIsNamedInTheGuardsCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source: %v", err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(fset, f, nil, 0) // no comments: a comment may give an example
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

// The behaviour does not change: a money string of any three capital letters keeps its exemption, a ninth-digit integer part is the most, and a fourth capital letter is not money.
func TestAMoneyStringOfAnyCurrencyCodeStaysExemptAndTheBoundHolds(t *testing.T) {
	for _, ok := range []string{"AAA 12,345.00", "ZZZ 123,456,789", "ABC 1,234"} {
		if got := payloadguard.MaskText(ok); got != ok {
			t.Errorf("%q must be shown as it is, got %q", ok, got)
		}
	}
	for _, bad := range []string{"AAA 1,234,567,890.00", "ABCD 12,345.00", "aaa 12,345.00"} {
		if got := payloadguard.MaskText(bad); got == bad {
			t.Errorf("%q has a run over four digits and is no money string; it must be masked, got %q", bad, got)
		}
	}
}
