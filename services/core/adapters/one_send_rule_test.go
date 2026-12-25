package adapters_test

// ING-17, A2081, design v4.3 §11.3: "No automatic resend anywhere on the path. One send by Noema must be one request on the wire. Every connector's
// network client is set so that it never resends by itself." This is the rule for every connector, read from the source: a connector file that builds an
// HTTP request whose method is not the literal http.MethodGet must make the request not replayable (req.GetBody = nil, or connectorsdk.NoReplay), so that
// Go's transport never resends it on a lost reused connection, whatever headers a caller's transport adds. Each connector's own wire test
// (resend_test.go) proves the behaviour; this test stops a new connector, or a new write in an old one, from relying on luck.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryConnectorWriteIsMadeNotReplayable(t *testing.T) {
	var checked int
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		writes, guarded := 0, false
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if name := callName(x.Fun); name == "http.NewRequestWithContext" || name == "http.NewRequest" {
					m := 0
					if name == "http.NewRequestWithContext" {
						m = 1
					}
					if len(x.Args) > m && callName(x.Args[m]) != "http.MethodGet" {
						writes++
					}
				}
				if strings.HasSuffix(callName(x.Fun), "NoReplay") {
					guarded = true
				}
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "GetBody" && i < len(x.Rhs) {
						if id, ok := x.Rhs[i].(*ast.Ident); ok && id.Name == "nil" {
							guarded = true
						}
					}
				}
			}
			return true
		})
		if writes > 0 {
			checked++
			if !guarded {
				t.Errorf("%s builds %d HTTP request(s) that are not GET and never makes them not replayable (req.GetBody = nil or connectorsdk.NoReplay): Go's transport can resend such a write by itself (A2081)", path, writes)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no connector write found: the rule checked nothing")
	}
}

func callName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name
		}
	case *ast.Ident:
		return x.Name
	}
	return ""
}
