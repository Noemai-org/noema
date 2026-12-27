package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// A2194 (STM-04; REQ-EXE-006, INV-30): the core starts its Temporal worker from one place, startHandled (wire_worker.go), the object whose Stop drains, whose readiness is read and
// whose death is reported. The tests build it through buildWorker and production through buildComposedWorkerWith, and both end in startHandled; no other function may call
// startWorker, or a second worker that nothing wires and nothing tests in the running process is back.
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
	if len(sites) != 1 || sites[0] != "wire_worker.go:startHandled" {
		t.Fatalf("startWorker is called from %v; want only wire_worker.go:startHandled (A2194: no second worker)", sites)
	}
}

// A2194: production reaches startHandled from buildComposedWorkerWith, and the process holds the handle, not the bare worker. A production start that skipped the handle would
// keep its Stop without a drain and its readiness without a stopped state.
func TestProductionStartsItsWorkerThroughTheTestedHandle(t *testing.T) {
	callers := map[string][]string{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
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
					if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "startHandled" {
						callers[name+":"+fn.Name.Name] = append(callers[name+":"+fn.Name.Name], "x")
					}
				}
				return true
			})
		}
	}
	want := map[string]bool{"wire_worker.go:buildWorker": true, "compose.go:buildComposedWorkerWith": true}
	for k := range callers {
		if !want[k] {
			t.Errorf("startHandled is called from %s; want only buildWorker and compose.go:buildComposedWorkerWith", k)
		}
	}
	for k := range want {
		if len(callers[k]) == 0 {
			t.Errorf("%s does not call startHandled", k)
		}
	}
}
