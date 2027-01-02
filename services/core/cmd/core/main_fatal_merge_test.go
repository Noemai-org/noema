package main

// BEN-39 (the merge of #1595 into #1588; REQ-OPS-001, INV-30): the core stops when any part that can die on its own dies. main.go hands mergeFatal the channels of the process's
// own parts (p.fatalChans()) and the three listeners main starts itself: the internal listener, the facade hop and the metrics listener. A merge that dropped one of them
// would leave a listener dead and the core serving; the image must build the two binaries Mode 2's stack runs beside the core. This test reads the sources; the behaviour of each
// channel is tested where it is made (stopping_test.go, compose_surfaces_test.go). SYNTHETIC (AGENT-25).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMainMergesEveryFatalChannelIntoTheServeLoop(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "mergeFatal" {
			for _, a := range c.Args {
				ast.Inspect(a, func(m ast.Node) bool {
					switch x := m.(type) {
					case *ast.Ident:
						seen = append(seen, x.Name)
					case *ast.SelectorExpr:
						seen = append(seen, x.Sel.Name)
					}
					return true
				})
			}
		}
		return true
	})
	for _, want := range []string{"fatalChans", "internalFatal", "hopFatal", "metricsFatal"} {
		found := false
		for _, s := range seen {
			found = found || s == want
		}
		if !found {
			t.Errorf("main.go's mergeFatal call names %v; it must name %s, or that part can die with the core still serving", seen, want)
		}
	}
}

func TestTheImageBuildsTheBinariesTheStacksRunBesideTheCore(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	var build string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "go build") {
			build = line
		}
	}
	for _, want := range []string{"./cmd/core", "./cmd/memoryrecorder", "./cmd/mcpfacade"} {
		if !strings.Contains(build, want+" ") && !strings.HasSuffix(build, want) {
			t.Errorf("the image's go build line does not build %s: %s", want, build)
		}
	}
}
