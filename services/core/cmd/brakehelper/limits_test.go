package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// ENV-04, AGENT-16, AGENT-25 (the Architect's order of 25 Dec 2026): every number the helper's code chooses is an agent's, so it sits in one const block that says SYNTHETIC and bench only, named below,
// and no other integer literal appears in main.go but the exit codes 0, 1 and 2. The helper is built only into the `bench-brake` image (tools/ci/test_core_image_has_no_publisher.py) and set only by the bench
// overlay (tools/ci/test_brake_helper_values_are_bench_only.py), so a number in this block cannot reach a deployable profile.
func TestEveryNumberTheHelperChoosesSitsInTheSyntheticBlock(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"maxMillis": true, "maxBodyCeiling": true, "maxRunsCeiling": true, "maxReply": true, "shutdownGraceSeconds": true, "maxHeaderBytes": true}
	var block *ast.GenDecl
	for _, d := range file.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST || g.Doc == nil || !strings.Contains(g.Doc.Text(), "SYNTHETIC") || !strings.Contains(g.Doc.Text(), "bench only") {
			continue
		}
		block = g
	}
	if block == nil {
		t.Fatal("no const block says SYNTHETIC and bench only: the helper's chosen numbers are not marked")
	}
	for _, s := range block.Specs {
		for _, n := range s.(*ast.ValueSpec).Names {
			delete(want, n.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("the synthetic block does not hold %v", want)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if n == block {
			return false
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.INT {
			switch lit.Value {
			case "0", "1", "2":
			default:
				t.Errorf("main.go:%d: the number %s is chosen outside the synthetic block", fset.Position(lit.Pos()).Line, lit.Value)
			}
		}
		return true
	})
}
