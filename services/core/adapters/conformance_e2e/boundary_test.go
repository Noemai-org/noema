package conformance_e2e

// CON-13 (INV-29, AGENT-12): the conformance suite and its wire fault proxy are test support. No non-test file of the core outside the suite's own directory imports them, so no failure mode
// can reach a build of the core. SYNTHETIC.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNothingInTheCoreImportsTheSuiteOutsideTests(t *testing.T) {
	wd, _ := os.Getwd()
	core := filepath.Join(wd, "..", "..")
	const suite = `"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance`
	own := filepath.Join(core, "platform", "connectorsdk", "conformance")
	seen := 0
	err := filepath.WalkDir(core, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.HasPrefix(p, own) {
			return err
		}
		seen++
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), suite) {
			t.Errorf("%s imports the conformance suite", p)
		}
		return nil
	})
	if err != nil || seen < 100 {
		t.Fatalf("the walk read %d files: %v", seen, err)
	}
}

func TestTheSDKImportsNothingFromExecutionOrAdapters(t *testing.T) { // an adapter may import it: the dependency runs one way
	wd, _ := os.Getwd()
	dir := filepath.Join(wd, "..", "..", "platform", "connectorsdk")
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		raw, _ := os.ReadFile(p)
		for _, banned := range []string{"services/core/execution", "services/core/adapters", "services/core/trust", "services/core/outcome", "services/core/record"} {
			if strings.Contains(string(raw), `"github.com/Noemai-org/noema/`+banned) {
				t.Errorf("%s imports %s", p, banned)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
