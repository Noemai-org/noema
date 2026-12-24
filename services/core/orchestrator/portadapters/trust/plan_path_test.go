package trustport

// PLN-03 (REQ-AG-003, REQ-AUD-002; A1956; SYNTHETIC): the admitting edges go from the planner's own answer to the Writer, and an ALLOW whose plan does not say how the graph admitted its steps
// is not recorded.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestTheWriterIsGivenThePlansPathAsTheIntakeCarriedIt(t *testing.T) {
	w := &recWriter{res: recGrants(2)}
	r := recRequest(t, 2)
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	want := &recorder.PlanCreated{GraphID: "work.graph.synthetic", GraphVersion: "1.0.0", IntentNode: "work.intent.synthetic", Nodes: []string{"node_a", "node_b"},
		Edges: []recorder.PlanEdge{{Step: 1, DependsOn: "node_a", Node: "node_b"}}}
	if len(w.got) != 1 || !reflect.DeepEqual(w.got[0].PlanCreated, want) {
		t.Fatalf("the Writer got %+v; want %+v", w.got[0].PlanCreated, want)
	}
	w.got[0].PlanCreated.Nodes[0] = "changed"
	if r.PlanPath.Nodes[0] != "node_a" {
		t.Error("the Writer's request shares the caller's list")
	}
	read := &recWriter{res: recGrants(0)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), read).Record(recCtx(t), recRequest(t, 0)); err != nil || len(read.got) != 1 || read.got[0].PlanCreated != nil {
		t.Errorf("a read: %v, %+v; want it recorded with no plan", err, read.got)
	}
}

func TestAnAllowWhosePlanDoesNotSayHowItWasAdmittedIsNotRecorded(t *testing.T) {
	for name, change := range map[string]func(r *intake.RecordRequest){
		"no path":        func(r *intake.RecordRequest) { r.PlanPath = nil },
		"a node missing": func(r *intake.RecordRequest) { r.PlanPath.Nodes = r.PlanPath.Nodes[:1] },
	} {
		b, w, r := &recBegin{tx: &recTx{}}, &recWriter{res: recGrants(2)}, recRequest(t, 2)
		change(&r)
		if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 {
			t.Errorf("%s: %v, %d writes; want ErrRecordRequest and none", name, err, len(w.got))
		}
	}
}
