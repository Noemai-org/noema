package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// A2194 (STM-04; REQ-EXE-006, INV-30): the core starts its Temporal worker from one place, buildComposedWorkerWith, over the activities the composition builds. A second
// builder that also calls startWorker is a second worker that nothing wires and nothing tests in the running process; it is not allowed back.
func TestTheCoreStartsItsWorkerFromOnePlaceOnly(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var sites []string
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "startWorker" {
						sites = append(sites, name+":"+fn.Name.Name)
					}
				}
				return true
			})
		}
	}
	if len(sites) != 1 || sites[0] != "compose.go:buildComposedWorkerWith" {
		t.Fatalf("startWorker is called from %v; want only compose.go:buildComposedWorkerWith (A2194: no second worker)", sites)
	}
}
