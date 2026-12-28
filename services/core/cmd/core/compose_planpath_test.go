package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/planner"
	execreg "github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// PLN-03 (REQ-AG-003, REQ-PLN-002; INV-18): the plans the shipped packs give are the ones they gave before the planner had the graph's edges. The hashes below were taken by this test from
// main at 78a91b241, before the change. Every value is SYNTHETIC.

type ppPlanner struct {
	graphs  plangraphs.Adapter
	node    string
	np      trustpack.NodePlan
	adapter trustport.PlannerAdapter
	req     intake.PlanRequest
}

// ppPlanners is, for every intent node of one pack that names a graph, the production planner over the pack's own graph and registry, and a request with a value for every
// param the graph's steps take.
func ppPlanners(t *testing.T, root, file string) []ppPlanner {
	t.Helper()
	pack, err := trustpack.LoadPack(os.DirFS(root), file)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := pack.NodePlans()
	if err != nil {
		t.Fatal(err)
	}
	reg, err := pack.Registry()
	if err != nil {
		t.Fatal(err)
	}
	var out []ppPlanner
	for node, np := range plans {
		slots, facts, params := map[string]plangraphs.SlotValue{}, map[string]string{}, map[string]map[string]string{}
		for _, s := range np.Slots {
			if s.Type == "Resource" {
				slots[s.Name] = plangraphs.SlotValue{Resolved: true, Value: s.ResourceKind + ":ref_synth1", Kind: plangraphs.SlotKindResource, ResourceKind: s.ResourceKind}
			}
		}
		for _, st := range np.Steps {
			params[st.CapabilityID] = map[string]string{}
			for _, p := range st.Params {
				switch {
				case p.HasMap:
					keys := make([]string, 0, len(p.MapValues))
					for k := range p.MapValues {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					slots[p.MapFrom] = plangraphs.SlotValue{Resolved: true, Value: keys[0], Kind: plangraphs.SlotKindReference}
				case p.Slot != "":
					if _, ok := slots[p.Slot]; !ok {
						slots[p.Slot] = plangraphs.SlotValue{Resolved: true, Value: "SYNTH", Kind: plangraphs.SlotKindReference}
					}
				case p.Fact != "":
					facts[p.Fact] = "1200"
				case p.PolicyParam != "":
					params[st.CapabilityID][p.PolicyParam] = "QUEUE_SYNTH"
				}
			}
		}
		graphs := plangraphs.Adapter{Pack: packPlanGraphs{plans: plans}, Intents: cpIntents{node: node, slots: slots}, Contexts: planContextsFromRequest{}, MaxTextBytes: 256}
		out = append(out, ppPlanner{node: node, np: np, graphs: graphs, adapter: trustport.PlannerAdapter{Registry: reg, Graphs: graphs, Magnitudes: newPackMagnitudes(pack)},
			req: intake.PlanRequest{TenantID: "ten_synth01", CorrelationID: "corr_synth0001", IntentID: "int_synth0001", IntentVersion: 1, IntentHash: "sha256:" + strings.Repeat("a", 64), IntentNode: node,
				WriteRequired: true, Facts: facts, PolicyParams: params, EvidencePacket: "sha256:" + strings.Repeat("b", 64)}})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].node < out[j].node })
	return out
}

// ppGolden is testdata/planpath_hashes.json: node, then the steps asked for, to the plan hash main gave.
func ppGolden(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "planpath_hashes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		t.Fatalf("%d hashes on record, %v", len(out), err)
	}
	return out
}

// Every graph an intent node of the frozen pack with work items, or of the shipped acct pack, names: every start of the chain as a first evaluation asks for it, and each later step alone as a continuation (A1258)
// does. The steps come in the same order and the plan has the same hash.
func TestThePlansOnRecordAreUnchanged(t *testing.T) {
	t.Parallel()
	golden, seen := ppGolden(t), map[string]bool{}
	for _, p := range []struct{ root, file string }{{workItemsRoot(), "fintech_v1.json"}, {psrcPacks(), "acct_v1.json"}} {
		for _, w := range ppPlanners(t, p.root, p.file) {
			var all []string
			for _, s := range w.np.Steps {
				all = append(all, s.CapabilityID)
			}
			var asks [][]string
			for i := range all {
				asks = append(asks, all[:i+1])
				if i > 0 {
					asks = append(asks, []string{all[i]})
				}
			}
			for _, ask := range asks {
				req := w.req
				req.Capabilities, req.Continuation = ask, ask[0] != all[0]
				plan, err := w.adapter.Plan(t.Context(), req)
				key := w.node + " " + strings.Join(ask, ",")
				if err != nil {
					t.Errorf("%s: %v", key, err)
					continue
				}
				var got []string
				for _, s := range plan.Steps {
					got = append(got, s.CapabilityID)
				}
				if !reflect.DeepEqual(got, ask) || plan.Hash != golden[key] {
					t.Errorf("%s: steps %v, hash %q; want the same steps and the hash %q", key, got, plan.Hash, golden[key])
				}
				seen[key] = true
			}
		}
	}
	if len(seen) != len(golden) {
		t.Errorf("%d plans compared, %d on record", len(seen), len(golden))
	}
}

// The shipped pack's three writes are planned to the very hashes on record. Its investigation only reads, so no plan of it is on record: its steps come in the graph's order, and two planners built apart give one hash.
func TestThePlansOfTheShippedPacksWritesAreUnchanged(t *testing.T) {
	t.Parallel()
	golden, writes := ppGolden(t), 0
	again := ppPlanners(t, psrcPacks(), "fintech_v1.json")
	for n, w := range ppPlanners(t, psrcPacks(), "fintech_v1.json") {
		req := w.req
		for _, s := range w.np.Steps {
			req.Capabilities = append(req.Capabilities, s.CapabilityID)
		}
		key := w.node + " " + strings.Join(req.Capabilities, ",")
		plan, err := w.adapter.Plan(t.Context(), req)
		if err != nil || len(plan.Steps) != len(req.Capabilities) || plan.Hash == "" {
			t.Fatalf("%s: %+v, %v", key, plan, err)
		}
		for i, s := range plan.Steps {
			if s.CapabilityID != req.Capabilities[i] {
				t.Errorf("%s: step %d is %s", key, i, s.CapabilityID)
			}
		}
		if want, ok := golden[key]; ok {
			writes++
			if plan.Hash != want {
				t.Errorf("%s: hash %q; want %q", key, plan.Hash, want)
			}
			continue
		}
		if other, err := again[n].adapter.Plan(t.Context(), req); err != nil || other.Hash != plan.Hash {
			t.Errorf("%s: hash %q and %q, %v; want one", key, plan.Hash, other.Hash, err)
		}
	}
	if writes != len(governedWrites) {
		t.Errorf("%d write plans compared, want %d", writes, len(governedWrites))
	}
}

// ppEscalation is the planner of the graph with the most steps of the frozen pack with work items (its escalation graph, PERD 24 G2): the shipped pack's graphs have no chain of writes (A2309).
func ppEscalation(t *testing.T) ppPlanner {
	t.Helper()
	var out ppPlanner
	for _, w := range ppPlanners(t, workItemsRoot(), "fintech_v1.json") {
		if len(w.np.Steps) > len(out.np.Steps) {
			out = w
		}
	}
	if len(out.np.Steps) < 3 || len(out.np.Edges) < 2 {
		t.Fatalf("the escalation graph has %d steps and %d edges; want a chain of three", len(out.np.Steps), len(out.np.Edges))
	}
	return out
}

// REQ-AG-003, the G2 escalate path: the plan is the create, evidence and route chain, and the planner says of each step which edge admitted it; as a continuation (A1258) the same edge admits
// the step alone, and the admission says that what it depends on is not in the plan.
func TestTheEscalatePathSaysWhichEdgeAdmittedEachStep(t *testing.T) {
	t.Parallel()
	w := ppEscalation(t)
	var built planner.Plan
	w.adapter.Build = func(reg *execreg.Registry, r planner.PathRequest) (planner.Plan, error) {
		p, err := planner.NewPath(reg, r)
		built = p
		return p, err
	}
	want := make([]planner.Admission, len(w.np.Steps))
	for i, s := range w.np.Steps {
		w.req.Capabilities = append(w.req.Capabilities, s.CapabilityID)
		want[i] = planner.Admission{NodeID: s.NodeID, Edges: []planner.Edge{}}
		if i > 0 {
			want[i].Edges = []planner.Edge{{NodeID: s.NodeID, DependsOn: w.np.Steps[i-1].NodeID}}
		}
	}
	if _, err := w.adapter.Plan(t.Context(), w.req); err != nil || !reflect.DeepEqual(built.Admissions(), want) {
		t.Fatalf("admissions %+v, %v; want %+v", built.Admissions(), err, want)
	}
	for i := 1; i < len(want); i++ {
		w.req.Capabilities, w.req.Continuation = []string{w.np.Steps[i].CapabilityID}, true
		one := want[i]
		one.Continued = true
		if _, err := w.adapter.Plan(t.Context(), w.req); err != nil || !reflect.DeepEqual(built.Admissions(), []planner.Admission{one}) {
			t.Errorf("step %d as a continuation: admissions %+v, %v; want %+v", i, built.Admissions(), err, one)
		}
	}
}

// REQ-AG-003, the negatives over that escalation graph: with an edge removed, with a step in the middle not planned, and with a later step alone on a first evaluation, there is no plan.
func TestTheEscalateGraphGivesNoPlanThatIsNotAPath(t *testing.T) {
	t.Parallel()
	whole := ppEscalation(t)
	var all []string
	for _, s := range whole.np.Steps {
		all = append(all, s.CapabilityID)
	}
	for name, c := range map[string]struct {
		ask   []string
		edges []trustpack.PlanEdge
	}{
		"an edge is missing":                   {all, whole.np.Edges[:len(whole.np.Edges)-1]},
		"the step in the middle is missing":    {[]string{all[0], all[2]}, whole.np.Edges},
		"a later step on the first evaluation": {all[1:2], whole.np.Edges},
	} {
		w := ppEscalation(t)
		w.np.Edges = c.edges
		w.graphs.Pack = packPlanGraphs{plans: map[string]trustpack.NodePlan{w.node: w.np}}
		w.adapter.Graphs = w.graphs
		w.req.Capabilities = c.ask
		plan, err := w.adapter.Plan(t.Context(), w.req)
		if !errors.Is(err, intake.ErrPlanInvalid) || !errors.Is(err, planner.ErrNotAPath) || plan.Hash != "" || len(plan.Steps) != 0 {
			t.Errorf("%s: plan %+v, %v; want no plan and ErrNotAPath", name, plan, err)
		}
	}
}

// REQ-AG-003, A868, A1258: Execution's plan source recomputes the plan of a grant on a later step of the escalation, which the stored inputs name alone, to the hash Trust planned.
func TestThePlanSourceRecomputesALaterStepOfTheEscalation(t *testing.T) {
	t.Parallel()
	w := ppEscalation(t)
	w.req.Capabilities, w.req.Continuation = []string{w.np.Steps[1].CapabilityID}, true
	trust, err := w.adapter.Plan(t.Context(), w.req)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[string]string{intake.EvidencePacketFact: w.req.EvidencePacket}
	for k, v := range w.req.Facts {
		facts[k] = v
	}
	src := planSource{Graphs: w.graphs, Registry: w.adapter.Registry, Magnitudes: w.adapter.Magnitudes}
	doc, hash, err := src.recompute(t.Context(), controller.Grant{TenantID: w.req.TenantID}, planInputs{CorrelationID: w.req.CorrelationID, IntentID: w.req.IntentID, IntentVersion: w.req.IntentVersion,
		IntentHash: w.req.IntentHash, IntentNode: w.node, Capabilities: w.req.Capabilities, PolicyParams: w.req.PolicyParams, Facts: facts})
	if err != nil || hash != trust.Hash || len(doc.Steps) != 1 {
		t.Errorf("recomputed %q with %d steps, %v; want Trust's plan %q", hash, len(doc.Steps), err, trust.Hash)
	}
}
