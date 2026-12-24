package signing_test

// SEC-21-3 (REQ-SEC-005; INV-29; SoT §47.4, F-5). The source of the module, read with go/parser: signing.LoadRing, which opens the private keys of one identity, is called only by a composition
// root under cmd/ (and by this package's own test support), so no service package (execution, outcome, trust, record and the rest) opens a key file, and none can open another power's. tools/lint
// (signing-ring-load) enforces the same in CI; this test makes it fail in `go test`, where the lint tool is not run.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyACompositionRootOpensAnIdentitysPrivateKeys(t *testing.T) {
	root := filepath.Join("..", "..")
	var callers []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		dir := filepath.ToSlash(rel)
		if dir == "cmd" || strings.HasPrefix(dir, "cmd/") || dir == "execution/signing" || strings.HasPrefix(dir, "execution/signing/") {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "LoadRing" {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "signing" {
						callers = append(callers, filepath.ToSlash(p))
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range callers {
		t.Errorf("%s calls signing.LoadRing outside a composition root", c)
	}
}
