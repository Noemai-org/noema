package custody_test

// SEC-20 (REQ-SEC-005, REQ-EXE-001; INV-01, INV-29; SoT §47.4). The import graph of the module, read from the source with go/parser: nothing outside package trust imports the private-key loader
// (trust/grants/trustkey), and Execution and Outcome do not reach package trust at all, so no chain of imports gives them a handle to a private key. tools/lint (signing-key-import,
// import-boundary) enforces the same in CI; this test makes the property fail in `go test`, where a lint tool is not run.

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const module = "github.com/Noemai-org/noema/services/core/"

// graph maps each package directory (relative to services/core) to the in-module directories it imports, over every file, tests included.
func graph(t *testing.T) (imports map[string]map[string]bool, files map[string][]string) {
	t.Helper()
	root := filepath.Join("..", "..")
	imports, files = map[string]map[string]bool{}, map[string][]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		dir := filepath.ToSlash(rel)
		if imports[dir] == nil {
			imports[dir] = map[string]bool{}
		}
		for _, im := range f.Imports {
			if path := strings.Trim(im.Path.Value, `"`); strings.HasPrefix(path, module) {
				imports[dir][strings.TrimPrefix(path, module)] = true
				files[dir+" -> "+strings.TrimPrefix(path, module)] = append(files[dir+" -> "+strings.TrimPrefix(path, module)], filepath.Base(p))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return imports, files
}

func under(dir, prefix string) bool { return dir == prefix || strings.HasPrefix(dir, prefix+"/") }

func TestOnlyPackageTrustImportsThePrivateKeyLoader(t *testing.T) {
	imports, _ := graph(t)
	if len(imports) < 100 {
		t.Fatalf("the walk found only %d packages: it is not reading the module", len(imports))
	}
	importers := 0
	for dir, set := range imports {
		for target := range set {
			if under(target, "trust/grants/trustkey") {
				importers++
				if !under(dir, "trust") {
					t.Errorf("%s imports the private-key loader", dir)
				}
			}
		}
	}
	if importers == 0 {
		t.Fatal("nothing imports the loader: the custody is not wired, or the walk misses it")
	}
}

// Execution and Outcome reach nothing under trust/, through any chain of imports in any file: so they reach neither the loader nor the custody.
func TestExecutionAndOutcomeDoNotReachTrustThroughAnyChainOfImports(t *testing.T) {
	imports, _ := graph(t)
	for _, root := range []string{"execution", "outcome"} {
		var starts []string
		for dir := range imports {
			if under(dir, root) {
				starts = append(starts, dir)
			}
		}
		if len(starts) == 0 {
			t.Fatalf("no package under %s", root)
		}
		sort.Strings(starts)
		for _, start := range starts {
			seen, stack := map[string]bool{}, []string{start}
			for len(stack) > 0 {
				d := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if seen[d] || under(d, "internal/contracts") { // the one meeting point of the three powers (the lint rule's exception)
					continue
				}
				seen[d] = true
				if under(d, "trust") {
					t.Errorf("%s reaches %s", start, d)
				}
				for next := range imports[d] {
					stack = append(stack, next)
				}
			}
		}
	}
}

// The custody is imported by the composition roots only: it hands out a Signer, so only a place that builds Trust may hold one.
func TestTheCustodyIsImportedByTheCompositionRootsOnly(t *testing.T) {
	imports, _ := graph(t)
	for dir, set := range imports {
		if set["trust/custody"] && !under(dir, "trust") && !under(dir, "cmd/core") && !under(dir, "cmd/grantdrill") {
			t.Errorf("%s imports trust/custody", dir)
		}
	}
}
