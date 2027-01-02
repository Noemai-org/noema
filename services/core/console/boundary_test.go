package console_test

// UI-08 console slice 6 (REQ-UI-003, REQ-SEC-004; INV-01, INV-03, INV-25; AGENT-22; A1904, A1903; the Architect's specification of 24 Dec 2026): analytics, health and every other screen of the console are
// read-only views that can never influence a decision. Trust, Execution and Outcome therefore never import any package of the console, so nothing the console reads, computes or shows can reach a grant, a
// decision or a verdict. The build's import closure proves it: no package linked into trust/, execution/ or outcome/ is a console package.

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/Noemai-org/noema/services/core/"

func TestTrustExecutionAndOutcomeLinkNoPackageOfTheConsole(t *testing.T) { // A1904
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "../trust/...", "../execution/...", "../outcome/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	powers := 0
	for _, d := range deps {
		rel, mine := strings.CutPrefix(d, module)
		if !mine {
			continue
		}
		if strings.HasPrefix(rel, "trust") || strings.HasPrefix(rel, "execution") || strings.HasPrefix(rel, "outcome") {
			powers++
		}
		if rel == "console" || strings.HasPrefix(rel, "console/") || strings.HasPrefix(rel, "cmd/console") {
			t.Errorf("a power links %s: what the console shows must never reach a decision, a grant or a verdict", d)
		}
	}
	if powers < 20 {
		t.Fatalf("only %d packages of the three powers were read: the closure was not read", powers)
	}
}
