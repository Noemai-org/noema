package adapters_test

// ING-17, A2081, design v4.3 §11.3: "No automatic resend anywhere on the path. One send by Noema must be one request on the wire. Every connector's
// network client is set so that it never resends by itself." This is the rule for every connector, read from the source: a connector file that builds an
// HTTP request whose method is not the literal http.MethodGet must make the request not replayable (req.GetBody = nil, or connectorsdk.NoReplay), so that
// Go's transport never resends it on a lost reused connection, whatever headers a caller's transport adds. Each connector's own wire test
// (resend_test.go) proves the behaviour; this test stops a new connector, or a new write in an old one, from relying on luck.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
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

// exemptFromTheTransportPair names the paths that build a write for a test and are not a connector: the wire-test intermediary models a hostile resender and has no transport of its own.
// They are still held to the per-request guard.
var exemptFromTheTransportPair = []string{"internal/wiretest/"}

// violationsOf reads one non-test source file and returns what it breaks of the rule, and how many non-GET requests it builds. The rule, per file with a write:
//  1. per request, not per file: in every function, each non-GET request is matched by one guard (`req.GetBody = nil` or a call to NoReplay) in that same function;
//  2. the file names `noReuse` (defined or called) and calls `onlyHTTP1` (a definition alone is not use): the single-use, HTTP/1.1-only write transport, because `GetBody = nil` alone does not stop an empty-body write being
//     resent over HTTP/2 (A2320);
//  3. no `Post` or `PostForm` call (http.Post, client.Post): they build the request inside the standard library, where the rule cannot guard it.
func violationsOf(path string, src []byte) (problems []string, writes int, err error) {
	fset := token.NewFileSet()
	f, perr := parser.ParseFile(fset, path, src, 0)
	if perr != nil {
		return nil, 0, perr
	}
	named, called := map[string]bool{}, map[string]bool{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			named[fn.Name.Name] = true
			fw, fg := countIn(fn.Body)
			writes += fw
			if fw > fg {
				problems = append(problems, fmt.Sprintf("%s: func %s builds %d non-GET request(s) and guards %d (req.GetBody = nil or connectorsdk.NoReplay, one per request): Go's transport can resend an unguarded write by itself (A2081)", path, fn.Name.Name, fw, fg))
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Post", "PostForm":
					problems = append(problems, fmt.Sprintf("%s calls .%s: the request is built where the one-send rule cannot guard it; build it with http.NewRequestWithContext and guard it (A2081)", path, sel.Sel.Name))
				}
			}
			if id, ok := c.Fun.(*ast.Ident); ok {
				named[id.Name], called[id.Name] = true, true
			}
		}
		return true
	})
	if writes > 0 && !exempt(path) && !(named["noReuse"] && called["onlyHTTP1"]) {
		problems = append(problems, path+" writes but does not name the write transport pair noReuse and onlyHTTP1: a guarded body alone does not stop an empty-body write being resent over HTTP/2 (A2320, A2081)")
	}
	return problems, writes, nil
}

func exempt(path string) bool {
	p := filepath.ToSlash(path)
	for _, e := range exemptFromTheTransportPair {
		if strings.Contains(p, e) {
			return true
		}
	}
	return false
}

// countIn returns how many non-GET requests a function body builds and how many guards it holds.
func countIn(body *ast.BlockStmt) (writes, guards int) {
	if body == nil {
		return 0, 0
	}
	ast.Inspect(body, func(n ast.Node) bool {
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
				guards++
			}
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "GetBody" && i < len(x.Rhs) {
					if id, ok := x.Rhs[i].(*ast.Ident); ok && id.Name == "nil" {
						guards++
					}
				}
			}
		}
		return true
	})
	return writes, guards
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
