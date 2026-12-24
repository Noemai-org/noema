package intake

// PLN-03 (REQ-AG-003; A1956; SYNTHETIC): T15 gives the Recorder the path of the plan T14 built, so the event that records the plan can say which edges admitted it.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestT15GivesTheRecorderThePathOfThePlan(t *testing.T) {
	path := &PlanPath{GraphVersion: "1.0.0", IntentNode: "work.intent.synthetic", Nodes: []string{"node_a"}, Edges: []PlanEdge{{Step: 0, DependsOn: "node_before", Node: "node_a"}}}
	f := newFake13()
	f.plan.Path = path
	if res := run13(t, newEval13(t, f)); res.Decision.Outcome() != decide.Allow {
		t.Fatalf("outcome %s, want ALLOW", res.Decision.Outcome())
	}
	if got := rec0(t, f); !reflect.DeepEqual(got.PlanPath, path) {
		t.Errorf("the Recorder was given the path %+v, want %+v", got.PlanPath, path)
	}
}
