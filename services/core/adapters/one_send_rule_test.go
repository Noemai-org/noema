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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestEveryConnectorWriteIsMadeNotReplayable(t *testing.T) {
	var checked int
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		problems, writes, perr := violationsOf(path, src)
		if perr != nil {
			return perr
		}
		if writes > 0 {
			checked++
		}
		for _, p := range problems {
			t.Error(p)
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

// violationsOf reads one non-test source file and returns what it breaks of the rule, and how many non-GET requests it builds.
func violationsOf(path string, src []byte) (problems []string, writes int, err error) {
	fset := token.NewFileSet()
	f, perr := parser.ParseFile(fset, path, src, 0)
	if perr != nil {
		return nil, 0, perr
	}
	guarded := false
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
	if writes > 0 && !guarded {
		problems = append(problems, path+" builds "+strconv.Itoa(writes)+" HTTP request(s) that are not GET and never makes them not replayable (req.GetBody = nil or connectorsdk.NoReplay): Go's transport can resend such a write by itself (A2081)")
	}
	return problems, writes, nil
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
