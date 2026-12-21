package plan

import (
	"os"
	"testing"

	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/routes"
)

// A894, A934: the environment record the vellum profile mounts parses, and each target it names has routes in routes.vellum.json.
func TestTheVellumEnvironmentRecordNamesOnlyTargetsThatHaveRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../config/environment.vellum.json")
	if err != nil {
		t.Fatal(err)
	}
	targets, err := ParseEnvironment(raw)
	if err != nil {
		t.Fatalf("the record does not parse: %v", err)
	}
	table, err := os.ReadFile("../../config/routes.vellum.json")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := routes.Parse(table)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) == 0 {
		t.Fatal("the record resolves no connector")
	}
	for ref, target := range targets {
		if tab.Lookup(target, "read_state") == nil && tab.Lookup(target, "get_account") == nil {
			t.Errorf("%s resolves to %s, which routes.vellum.json has no read route for", ref, target)
		}
	}
}
