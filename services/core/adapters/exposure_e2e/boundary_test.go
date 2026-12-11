package exposuree2e_test

// This directory holds the end-to-end test of Outcome's post-remedy events leading Trust's driver to release or keep the room of an exposure reservation, through the Record only (A1138; REQ-TRU-014,
// REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-38; tasks TRU-17, OUT-06 slice 3, OUT-07). It has no production code and no doc.go or README.md: its notes are these comments (A1177).
//
// It lives under adapters/ for the reason outcome_e2e does: the architecture lint (import-boundary) forbids trust, execution and outcome from importing each other, in test files too, and this test must
// hold Outcome's writers (outcome/postremedy and the finding store) and Trust's Meter and Driver (trust/exposure) in one place. The hand-off in the tests is the Record and nothing else: Outcome writes
// with its own tenant login, Trust's Driver reads the tenant's verified Record rows with its own login, and no object passes from one to the other. SYNTHETIC data only (AGENT-25).
//
// Scenarios (scenarios_test.go, replays_test.go, powers_test.go), each starting from a real reservation made through Trust's Meter:
//   1. NO_LATE_SUCCESS close: Trust writes EXPOSURE_RELEASED{WATCH_CLOSED} and a reservation of the freed size is admitted.
//   2. LATE_SUCCESS close after an incident: nothing is released; the excess is recorded as EXPOSURE_RECORDED; a new reservation is refused when over the cap.
//   3. The A985 finding (EFFECT_CONFIRMED, FOUND) of an UNKNOWN slot settles it to APPLIED and opens the watch in its own transaction (A1167); an immediate late success of the original closes it
//      LATE_SUCCESS; Trust's Driver never releases.
//   4. A NO_LATE_SUCCESS close of a watch with an incident is refused by the database (SQLSTATE 23000) and by Trust's recheck; the incident is recorded once per watch and then skipped (A1159).
//   5. An unspent expired grant is released by Trust and a spent grant's reservation is not (A1130).
//   6. Every opener, closer and driver run again, the Driver three at once: no event or row twice.
//   7. Each login's refusal on the other's tables and functions (42501); another tenant sees nothing.
// Not run end to end: the verdict store's opener (A1132) needs the verifier's receipt world. The find_effect port is a fixed answer (the connector's answer as data); no failure mode is mocked. The test
// clock is the real instant plus a forward offset (driftClock). To run: from services/core, go test ./adapters/exposure_e2e/... -count=1 (needs PostgreSQL with pgsodium through internal/testpg).

// TRU-17, A1138 (SoT 51, AGENT-19; INV-38, INV-14): the two production packages still meet only in the Record and the contract. This package, the composition layer of the test, is the one place that
// imports both; neither production package imports the other or this package, directly or through anything else they import, and this package has no production code.

import (
	"go/parser"
	"go/token"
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

// This package is a test package: it has no non-test Go file at all (A1177), and it imports nothing of the repository outside services/core.
func TestThisPackageHasNoProductionCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		t.Errorf("%s is a non-test Go file in a package that has none", f)
	}
}
