package main

// EXE-18 (REQ-TRU-010, REQ-EXE-001; INV-02, INV-14, AGENT-09; A1853, A1854, A1884; SYNTHETIC): the delivery of a handoff is planned for every kind of matter, from Trust's own facts and nothing else, and no
// other plan changes because a pack declares one.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const chgTarget = "synthetic.kind:txn_synth1"

func chgFacts() map[string]string {
	return map[string]string{intake.HandoffRefFact: "hof_synth01", intake.HandoffDecisionFact: "dec_synth01", intake.HandoffReasonFact: "TARGET_FROZEN", intake.HandoffUnresolvedFact: "syn.act.fix",
		intake.HandoffEvidenceFact: "evs_synth01", intake.HandoffTargetFact: "synthetic.kind:****nth1"}
}

// chgPlan plans one request for a stored intent of the node, through the Planner the composition builds.
func chgPlan(t *testing.T, p *trustpack.Pack, node string, write bool, facts map[string]string, capabilities ...string) (intake.Plan, error) {
	t.Helper()
	doc := map[string]any{"tenant_id": cplTenant, "intent_id": cplIntent, "correlation_id": "cor_synthetic1", "intent_node": node, "status": "VALIDATED", "version": 1, "slots": map[string]any{}}
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	a := cplAdmitted(t, map[string]any{})
	a.IntentNode, a.JSON, a.IntentHash = node, canon, "sha256:"+hex.EncodeToString(sum[:])
	admitted := cplSlotsOf(a)
	admitted.TargetRef = chgTarget
	pl, missing, err := buildPlanner(plannerInputs{Pack: p, Intents: cplIntentsFake{a: admitted}, Docs: cplDocsFake{a: a}, MaxTextBytes: 256})
	if err != nil || len(missing) != 0 {
		t.Fatalf("buildPlanner: missing %v, err %v", missing, err)
	}
	return pl.Plan(t.Context(), intake.PlanRequest{TenantID: cplTenant, IntentID: cplIntent, IntentVersion: 1, IntentHash: a.IntentHash, IntentNode: node, WriteRequired: write, Capabilities: capabilities, Facts: facts})
}

func TestADeliveryIsPlannedForAnyKindOfMatterFromTrustsFactsAlone(t *testing.T) {
	p := chsPack(t)
	withGraph, _ := cplEscalationPlan(t, p)
	facts := chgFacts()
	facts["free_note"] = "SYNTHETIC text that must not travel" // a fact no param names goes nowhere
	want, err := crypto.HashOf(map[string]any{"handoff_ref": "hof_synth01", "decision_ref": "dec_synth01", "reason": "TARGET_FROZEN", "unresolved": "syn.act.fix", "evidence_refs": "evs_synth01",
		"target_ref": "synthetic.kind:****nth1"})
	if err != nil {
		t.Fatal(err)
	}
	for name, node := range map[string]string{"a matter with a graph of its own": withGraph, "a matter with no graph": "syn.meta.no_graph"} {
		plan, err := chgPlan(t, p, node, true, facts, chsDelivery())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(plan.Steps) != 1 || plan.Steps[0].CapabilityID != chsDelivery() || plan.Steps[0].TargetRef != chgTarget || plan.Steps[0].ParamsHash != want {
			t.Errorf("%s: plan %+v; want the one delivery step with exactly the six params", name, plan)
		}
	}
}

func TestADeliveryWithAFactMissingIsNotPlanned(t *testing.T) {
	p := chsPack(t)
	for name := range chgFacts() {
		facts := maps.Clone(chgFacts())
		delete(facts, name)
		if plan, err := chgPlan(t, p, "syn.meta.no_graph", true, facts, chsDelivery()); !errors.Is(err, intake.ErrPlanInvalid) {
			t.Errorf("without %s: plan %+v, err %v; want a refusal", name, plan, err)
		}
	}
}

func TestNoOtherPlanChangesBecauseAPackDeclaresAHandoff(t *testing.T) {
	declared, plain := chsPack(t), decPack(t)
	node, np := cplEscalationPlan(t, declared)
	other := np.Steps[0].CapabilityID
	for name, tc := range map[string]struct {
		pack *trustpack.Pack
		node string
		caps []string
	}{
		"the delivery beside another capability": {declared, node, []string{chsDelivery(), other}},
		"another capability with no graph":       {declared, "syn.meta.no_graph", []string{other}},
		"a write that names no capability":       {declared, "syn.meta.no_graph", nil},
		"a pack that declares no delivery":       {plain, "syn.meta.no_graph", []string{chsDelivery()}},
	} {
		if plan, err := chgPlan(t, tc.pack, tc.node, true, chgFacts(), tc.caps...); err == nil {
			t.Errorf("%s: plan %+v; want the refusal it had", name, plan)
		}
	}
	if plan, err := chgPlan(t, declared, "syn.meta.no_graph", false, nil); err == nil {
		t.Errorf("a read of a matter with no graph: plan %+v; want the refusal it had", plan)
	}
	a, errA := chgPlan(t, declared, node, false, nil)
	b, errB := chgPlan(t, plain, node, false, nil)
	if errA != nil || errB != nil || !reflect.DeepEqual(a, b) {
		t.Errorf("a read's plan: %+v (%v) and %+v (%v); want the same one", a, errA, b, errB)
	}
}

// Execution forms the plan again (E5): it must come from the same graph, or no grant of a delivery could ever be spent.
func TestExecutionFormsADeliverysPlanFromTheSameGraph(t *testing.T) {
	src, err := planSourceOfPack(writePathIn{Parts: &executionParts{ExecutionPools: psPools(t)}}, chsPack(t), 256, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := src.Graphs.(handoffGraphs)
	if !ok || len(g.deliveries) != 1 || g.deliveries[0] != chsDelivery() {
		t.Fatalf("graphs %T; want the handoff's graph beside the matter's own", src.Graphs)
	}
	if src, err = planSourceOfPack(writePathIn{Parts: &executionParts{ExecutionPools: psPools(t)}}, decPack(t), 256, time.Second); err != nil {
		t.Fatal(err)
	} else if _, ok := src.Graphs.(handoffGraphs); ok {
		t.Error("a pack that declares no delivery has a handoff graph")
	}
}

type chgAsked struct{ n int }

func (a *chgAsked) Graph(context.Context, intake.PlanRequest) (trustport.PlanGraph, error) {
	a.n++
	return trustport.PlanGraph{}, nil
}

func TestOnlyARequestForTheDeliveryAloneIsAnsweredFromTheHandoffsGraph(t *testing.T) {
	for name, tc := range map[string]struct {
		caps []string
		own  bool
	}{
		"the delivery alone":           {[]string{"syn.act.deliver"}, true},
		"another capability":           {[]string{"syn.act.fix"}, false},
		"no capability":                {nil, false},
		"the delivery and another":     {[]string{"syn.act.deliver", "syn.act.fix"}, false},
		"another and the delivery":     {[]string{"syn.act.fix", "syn.act.deliver"}, false},
		"the delivery named two times": {[]string{"syn.act.deliver", "syn.act.deliver"}, false},
	} {
		own, next := &chgAsked{}, &chgAsked{}
		if _, err := (handoffGraphs{deliveries: []string{"syn.act.deliver"}, handoff: own, next: next}).Graph(t.Context(), intake.PlanRequest{Capabilities: tc.caps}); err != nil {
			t.Fatal(err)
		}
		if own.n+next.n != 1 || (own.n == 1) != tc.own {
			t.Errorf("%s: the handoff's graph was asked %d times and the matter's own %d; want the handoff's: %v", name, own.n, next.n, tc.own)
		}
	}
}

// EL's P2 on noema#1717 (REQ-TRU-010, REQ-EXE-001; INV-03): the graph is one step, and a graph with two steps of one node id would make a plan hash and a step index ambiguous. More than one declared
// delivery is refused here, whatever packcheck allows.
func TestMoreThanOneDeclaredDeliveryGivesNoGraph(t *testing.T) {
	for name, deliveries := range map[string][]string{"none": nil, "two": {"syn.deliver.a", "syn.deliver.b"}, "the same twice": {"syn.deliver.a", "syn.deliver.a"}} {
		g, err := handoffPackGraph{deliveries: deliveries}.ActionGraph(t.Context(), "syn.node")
		if err == nil || len(g.Steps) != 0 {
			t.Errorf("%s: got %d steps and error %v; want no graph and an error", name, len(g.Steps), err)
		}
	}
	g, err := handoffPackGraph{deliveries: []string{"syn.deliver.a"}}.ActionGraph(t.Context(), "syn.node")
	if err != nil || len(g.Steps) != 1 || g.Steps[0].NodeID != "deliver_handoff" || g.Steps[0].CapabilityID != "syn.deliver.a" {
		t.Errorf("one delivery: %+v, %v", g, err)
	}
}

// EL's P2 on noema#1717: handoffGraphVersion is bumped by hand, and a change of the parameter list without a bump would leave a grant in flight naming a plan nobody can form again. The list and the
// version are pinned together: changing either fails this test until the other and the pin are changed on purpose.
func TestTheHandoffParamsArePinnedToTheGraphVersion(t *testing.T) {
	names := make([]string, len(handoffParams))
	for i, p := range handoffParams {
		names[i] = p.Name + "=" + p.Ref
	}
	got := handoffGraphVersion + "|" + strings.Join(names, ",")
	sum := sha256.Sum256([]byte(got))
	const want = "9f6c59b5bda3db726fe73777349f37c2286b1c6812a5ba9aa780b0227c993f61"
	if h := hex.EncodeToString(sum[:]); h != want {
		t.Fatalf("the parameter list or the graph version changed: %q has digest %s; bump handoffGraphVersion for a changed list and update the pin", got, h)
	}
}
