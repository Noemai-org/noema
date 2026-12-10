package exposuree2e_test

// TRU-17, A1138 (SoT 51, AGENT-19; INV-38, INV-14): the two production packages still meet only in the Record and the contract. This package, the composition layer of the test, is the one place that
// imports both; neither production package imports the other or this package, directly or through anything else they import, and this package has no production code.

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const modulePrefix = "github.com/Noemai-org/noema/services/core/"

// deps are the in-module packages the production code of a package imports, directly or not (go list -deps, which leaves the test files out), without the package itself.
func deps(t *testing.T, pkg string) []string {
	t.Helper()
	bin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("go is not on the path: %v", err)
	}
	cmd := exec.CommandContext(ctx(t), bin, "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./"+pkg)
	cmd.Dir = "../.." // services/core
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	var in []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if p, ok := strings.CutPrefix(line, modulePrefix); ok && p != pkg {
			in = append(in, p)
		}
	}
	sort.Strings(in)
	if len(in) == 0 {
		t.Fatalf("go list %s found no in-module dependency: the listing is not reading the package", pkg)
	}
	return in
}

func TestNeitherProductionPackageImportsTheOtherNorTheE2EPackage(t *testing.T) {
	trustDeps, outcomeDeps := deps(t, "trust/exposure"), deps(t, "outcome/postremedy")
	for _, c := range []struct {
		pkg       string
		deps      []string
		forbidden []string
	}{
		{"trust/exposure", trustDeps, []string{"outcome/", "execution/", "adapters"}},
		{"outcome/postremedy", outcomeDeps, []string{"trust/", "execution/", "adapters"}},
	} {
		for _, d := range c.deps {
			for _, bad := range c.forbidden {
				if strings.HasPrefix(d, bad) {
					t.Errorf("%s reaches %s (through its imports): the other power is reached through the Record only", c.pkg, d)
				}
			}
		}
	}
	// what they share is the Record's writer and the contract, the platform and nothing of either power
	seen := map[string]bool{}
	for _, d := range trustDeps {
		seen[d] = true
	}
	for _, d := range outcomeDeps {
		if seen[d] && !strings.HasPrefix(d, "internal/contracts") && !strings.HasPrefix(d, "record/") && !strings.HasPrefix(d, "platform/") {
			t.Errorf("both packages import %s: they share the Record and the contract, nothing else", d)
		}
	}
}

// The files of the two packages, tests included, import neither the other power nor this package (the existing boundary tests of each package check their own; this checks the pair from outside).
func TestNoFileOfEitherPackageNamesTheOtherPowerOrThisPackage(t *testing.T) {
	for dir, banned := range map[string][]string{
		"../../trust/exposure":     {"/outcome/", "adapters/exposure_e2e"},
		"../../outcome/postremedy": {"/trust/", "adapters/exposure_e2e"},
	} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no files in %s: %v", dir, err)
		}
		for _, f := range files {
			af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, im := range af.Imports {
				p := strings.Trim(im.Path.Value, `"`)
				if !strings.HasPrefix(p, modulePrefix) {
					continue
				}
				for _, b := range banned {
					if strings.Contains(strings.TrimPrefix(p, modulePrefix), strings.TrimPrefix(b, "/")) {
						t.Errorf("%s imports %s", f, p)
					}
				}
			}
		}
	}
}

// This package is a test package: its only non-test Go file is doc.go, which holds no code, and it imports nothing of the repository outside services/core.
func TestThisPackageHasNoProductionCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		if f != "doc.go" {
			t.Errorf("%s is production code in a package that has none", f)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "\nimport") || strings.Contains(string(b), "\nfunc ") {
			t.Errorf("%s holds code", f)
		}
	}
}
