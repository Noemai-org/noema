package signing_test

// SEC-21-3 (REQ-SEC-005; INV-29; SoT §47.4, F-5). The source of the module, read with go/parser: signing.LoadRing, which opens the private keys of one identity, is called only by a composition
// root under cmd/ (and by this package's own test support), so no service package (execution, outcome, trust, record and the rest) opens a key file, and none can open another power's. tools/lint
// (signing-ring-load) enforces the same in CI; this test makes it fail in `go test`, where the lint tool is not run.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyACompositionRootOpensAnIdentitysPrivateKeys(t *testing.T) {
	for _, c := range loadRingCallers(t, filepath.Join("..", "..")) {
		t.Errorf("%s calls signing.LoadRing outside a composition root", c)
	}
}

// The check finds a seeded violation and passes a composition root: a mutation guard for the walk itself.
func TestTheLoadRingWalkFindsASeededCallAndAllowsACompositionRoot(t *testing.T) {
	root := t.TempDir()
	src := "package x\n\nimport \"github.com/Noemai-org/noema/services/core/execution/signing\"\n\nfunc f() { _, _ = signing.LoadRing(\"core-outcome\", \"\", signing.Options{}) }\n"
	for _, dir := range []string{"outcome", "trust/grants", "record/chain", "cmd/core", "execution/signing/signingtest"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "x.go"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "outcome", "y_test.go"), []byte(src), 0o600); err != nil { // a test file is not production code
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range loadRingCallers(t, root) {
		got[filepath.ToSlash(c)] = true
	}
	for _, dir := range []string{"outcome", "trust/grants", "record/chain"} {
		if !got[filepath.ToSlash(filepath.Join(root, dir, "x.go"))] {
			t.Errorf("%s: a call to signing.LoadRing was not found", dir)
		}
	}
	for _, dir := range []string{"cmd/core", "execution/signing/signingtest"} {
		if got[filepath.ToSlash(filepath.Join(root, dir, "x.go"))] {
			t.Errorf("%s: a composition root or test support was flagged", dir)
		}
	}
	if got[filepath.ToSlash(filepath.Join(root, "outcome", "y_test.go"))] || len(got) != 3 {
		t.Errorf("flagged %v; want the three service packages and no test file", got)
	}
}

// EL's P2 on noema#1692: the walk matches the import's resolved path, not the identifier `signing`, so an alias, a dot import and a function value are found too.
func TestTheLoadRingWalkResolvesAnAliasADotImportAndAFunctionValue(t *testing.T) {
	const imp = "github.com/Noemai-org/noema/services/core/execution/signing"
	cases := map[string]string{
		"alias":     "package x\n\nimport s \"" + imp + "\"\n\nfunc f() { _, _ = s.LoadRing(\"core-outcome\", \"\", s.Options{}) }\n",
		"value":     "package x\n\nimport \"" + imp + "\"\n\nvar f = signing.LoadRing\n",
		"dot":       "package x\n\nimport . \"" + imp + "\"\n\nfunc f() { _, _ = LoadRing(\"core-outcome\", \"\", Options{}) }\n",
		"unrelated": "package x\n\ntype signing struct{}\n\nfunc (signing) LoadRing() {}\n\nfunc f() { signing{}.LoadRing() }\n",
	}
	root := t.TempDir()
	for name, src := range cases {
		if err := os.MkdirAll(filepath.Join(root, "outcome", name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "outcome", name, "x.go"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]bool{}
	for _, c := range loadRingCallers(t, root) {
		got[filepath.Base(filepath.Dir(c))] = true
	}
	for _, name := range []string{"alias", "value", "dot"} {
		if !got[name] {
			t.Errorf("%s: a use of the ring loader was not found", name)
		}
	}
	if got["unrelated"] {
		t.Error("a method named LoadRing on an unrelated type was flagged")
	}
}

const signingImportPath = "github.com/Noemai-org/noema/services/core/execution/signing"

// loadRingCallers returns the non-test files under root, outside cmd/ and execution/signing, that call signing.LoadRing.
func loadRingCallers(t *testing.T, root string) []string {
	t.Helper()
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
		local, dot := "", false
		for _, spec := range f.Imports {
			if strings.Trim(spec.Path.Value, "\"`") != signingImportPath {
				continue
			}
			switch {
			case spec.Name == nil:
				local = "signing"
			case spec.Name.Name == ".":
				dot = true
			case spec.Name.Name != "_":
				local = spec.Name.Name
			}
		}
		if local == "" && !dot {
			return nil
		}
		selectors := map[*ast.Ident]bool{}
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.SelectorExpr:
				selectors[v.Sel] = true
				if x, ok := v.X.(*ast.Ident); ok && v.Sel.Name == "LoadRing" && local != "" && x.Name == local {
					found = true
				}
			case *ast.Ident:
				if dot && v.Name == "LoadRing" && !selectors[v] {
					found = true
				}
			}
			return true
		})
		if found {
			callers = append(callers, filepath.ToSlash(p))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return callers
}
