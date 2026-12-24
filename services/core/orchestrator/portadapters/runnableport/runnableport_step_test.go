package runnableport_test

// A1258 (item 1; REQ-AG-001, REQ-TRU-010; INV-16): a step is asked about its own node only: its own preconditions and the conditions of the edges into it. The create step is never asked for
// the case id, which has no source before the case exists; a later step runs on the case its fresh snapshot holds, and on a snapshot without the case it is not runnable. A missing list
// is never an empty one. Every value is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnableport"
)

func TestTheCreateStepIsNotAskedForTheCaseID(t *testing.T) {
	a, g := adapterOver(t, factsFor("RESOLVED", 1, nil, nil))
	whole, err := a.Graphs.GraphOf(tctx(t), tenant, node)
	if err != nil {
		t.Fatal(err)
	}
	root := capsOf(g, g.Roots...)[0]
	for _, p := range runnableport.StepGraph(whole, root).Nodes[0].Preconditions {
		if strings.Contains(p, "case_id") || strings.Contains(p, "evidence_packet_hash") {
			t.Errorf("the root step is asked %q; it has no case yet", p)
		}
	}
	q := query()
	q.CapabilityID = root
	got, err := a.Runnable(tctx(t), q) // facts that hold no case_id and no packet: the facts of the root alone
	if err != nil || len(got) != 1 || got[0] != root {
		t.Fatalf("Runnable = %v, %v; want the root step alone", got, err)
	}
}

func TestALaterStepRunsOnTheCaseItsFreshSnapshotHoldsAndNotOnAStaleOne(t *testing.T) {
	_, g := adapterOver(t, factsFor("RESOLVED", 1, nil, nil))
	later := capsOf(g, g.Nodes[len(g.Nodes)-1].NodeID)[0]
	made := predicate.Row{"id": predicate.Ref("cas_synth01"), "subject": predicate.Ref("res_synthetic_1"), "epoch": predicate.Int(1), "status": predicate.Enum("OPEN")}
	vars := map[string]predicate.Value{"case_id": predicate.Ref("cas_synth01"), "evidence_packet_hash": predicate.Str("sha256:synthetic")}
	q := query()
	q.CapabilityID = later

	fresh, _ := adapterOver(t, factsFor("RESOLVED", 1, []predicate.Row{made}, vars))
	if got, err := fresh.Runnable(tctx(t), q); err != nil || len(got) != 1 || got[0] != later {
		t.Errorf("on the fresh snapshot Runnable = %v, %v; want the later step", got, err)
	}
	stale, _ := adapterOver(t, factsFor("RESOLVED", 1, nil, vars))
	if got, err := stale.Runnable(tctx(t), q); err != nil || len(got) != 0 {
		t.Errorf("on the snapshot sealed before the create Runnable = %v, %v; want no step and no error", got, err)
	}
}

func TestACapabilityThatIsNoStepOfTheGraphIsNeverRunnable(t *testing.T) {
	a, _ := adapterOver(t, factsFor("RESOLVED", 1, nil, nil))
	q := query()
	q.CapabilityID = "x.cap.not_in_the_graph"
	if got, err := a.Runnable(tctx(t), q); len(got) != 0 {
		t.Errorf("Runnable = %v, %v; want nothing", got, err)
	}
}
