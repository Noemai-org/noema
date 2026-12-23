package main

// A1316 (REQ-VER-001, REQ-VER-002, REQ-EXE-006; INV-04, INV-14, AGENT-21): the composition holds for EVERY write node of EVERY pack graph, not for the first one a run happened to reach. For each
// write: (a) the pack gives an Outcome request, (b) a verifier request builds from realistic receipt facts, and (c) the entity the outcome's predicate reads has a registered reader. This is the
// test whose absence let G1 fail three days in a row on the evidence and route writes. Identifiers are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// knownUnserved are the write capabilities whose outcome reads an entity no reader serves yet. This list is exact: when a reader lands the entry must be removed, and a new gap is a failure. It
// is empty since EXE-05 gave the complaint reference its reader (it held DEBT-UND-15-1).
var knownUnserved = map[string]string{}

type graphWrite struct{ graph, node, capability string }

func writesOfEveryGraph(t *testing.T) []graphWrite {
	t.Helper()
	files, err := filepath.Glob("../../../../packs/fintech/graph/g*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no pack graphs: %v", err)
	}
	var out []graphWrite
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			GraphID string `json:"graph_id"`
			Nodes   []struct {
				NodeID       string `json:"node_id"`
				Kind         string `json:"kind"`
				CapabilityID string `json:"capability_id"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatal(err)
		}
		for _, n := range g.Nodes {
			if n.Kind == "WRITE" {
				out = append(out, graphWrite{g.GraphID, n.NodeID, n.CapabilityID})
			}
		}
	}
	if len(out) < 4 {
		t.Fatalf("only %d write nodes found in the pack's graphs", len(out))
	}
	return out
}

func realisticInputs(t *testing.T, o request.Outcome) request.Inputs {
	t.Helper()
	params := map[string]string{}
	for _, src := range o.Bindings {
		if src.Kind == request.FromPlanParam {
			params[src.Name] = "synthetic_" + src.Name
		}
	}
	epoch := 1
	return request.Inputs{
		VerificationID: "vrf_chain",
		Receipt: request.Receipt{ReceiptID: "rcp_chain", TenantID: "ten_aa", GrantID: "grt_chain", PrincipalID: "usr_100", IdempotencyKey: "idk_chain", State: "OUTCOME_UNKNOWN",
			Document: []byte("{}"), SigKeyID: "key_1", SigValue: "sig_1"},
		Authenticity:     outcomeverifier.AuthValid,
		Plan:             request.Plan{TenantID: "ten_aa", IntentID: "int_chain", IntentHash: "ih", PlanHash: "ph", Steps: []request.Step{{CapabilityID: o.Capability.ID, Params: params}}},
		Expect:           request.Expect{TenantID: "ten_aa", IntentID: "int_chain", IntentHash: "ih", PlanHash: "ph"},
		StepCapabilityID: o.Capability.ID, Capability: o.Capability, Outcome: o.Definition,
		Subject: "sim.transaction:TX1", SubjectVariable: o.SubjectVariable, Bindings: o.Bindings, Epoch: &epoch,
	}
}

func TestEveryWriteOfEveryPackGraphHasAVerifiableOutcomeAndAReader(t *testing.T) {
	outcomes, err := newPackOutcomes(wpPackBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	caseCap, recordCap := firstPackID("cap.create_escalation_case"), firstPackID("cap.record_investigation_evidence")
	sources := map[string]effectread.Source{}
	for _, id := range governedCapabilities(t) {
		sources[id] = effectread.StubSource{}
	}
	governed, gerr := outcomes.effectReaders(sources)
	if gerr != nil {
		t.Fatalf("the governed readers: %v", gerr)
	}
	readers, rerr := outcomes.readers(caseCap, stubTarget{}, recordCap, stubTarget{}, governed)
	if rerr != nil {
		t.Fatalf("the readers of the pack's outcomes: %v", rerr)
	}
	if readers, rerr = outcomes.withComplaints(readers, firstPackID("cap.log_complaint_reference"), nil); rerr != nil {
		t.Fatalf("the complaint reader: %v", rerr)
	}
	unserved := map[string]bool{}
	for _, w := range writesOfEveryGraph(t) {
		w := w
		t.Run(w.graph+"."+w.node, func(t *testing.T) {
			o, err := outcomes.For(context.Background(), "ten_aa", w.capability)
			if err != nil {
				t.Fatalf("(a) no Outcome request for %s: %v", w.capability, err)
			}
			req, err := request.Build(realisticInputs(t, o))
			if err != nil {
				t.Fatalf("(b) no verifier request for %s from realistic receipt facts: %v", w.capability, err)
			}
			if req.TransactionRef == "" || req.ReceiptID == "" || !req.QueryableByKey || len(req.Bindings) != len(o.Bindings) {
				t.Fatalf("(b) the request for %s is incomplete: %+v", w.capability, req)
			}
			entity, err := outcomes.targetEntityOf(w.capability)
			if err != nil {
				t.Fatalf("(c) the outcome of %s reads no single entity: %v", w.capability, err)
			}
			if _, ok := readers[entity]; !ok {
				if _, known := knownUnserved[w.capability]; !known {
					t.Fatalf("(c) the entity %q of %s has no registered reader", entity, w.capability)
				}
				unserved[w.capability] = true
			}
		})
	}
	var got, want []string
	for c := range unserved {
		got = append(got, c)
	}
	for c := range knownUnserved {
		want = append(want, c)
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) || (len(got) > 0 && got[0] != want[0]) {
		t.Fatalf("the list of writes with no reader is %v, the debt entry lists %v: the two must agree", got, want)
	}
}

// governedCapabilities are the capabilities the pack declares as governed writes: the data decides which they are, the test names none.
func governedCapabilities(t *testing.T) []string {
	t.Helper()
	var doc struct {
		Capabilities []struct {
			ID       string          `json:"capability_id"`
			Governed json.RawMessage `json:"governed_write"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range doc.Capabilities {
		if len(c.Governed) > 0 {
			out = append(out, c.ID)
		}
	}
	if len(out) < 2 {
		t.Fatalf("the pack declares %d governed capabilities", len(out))
	}
	return out
}

type stubTarget struct{}

func (stubTarget) FindRecords(context.Context, outcomeverifier.TargetQuery) (outcomeverifier.TargetPage, error) {
	return outcomeverifier.TargetPage{}, nil
}

// A1316: the binding declares its subject variable, whatever its source; a binding with none, one that is not among its variables, or one bound to the epoch is refused and never guessed.
func TestABindingMustDeclareASubjectVariableAmongItsOwn(t *testing.T) {
	raw := wpPackBytes(t)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(b map[string]any){
		"none declared":  func(b map[string]any) { delete(b, "subject_variable") },
		"not a variable": func(b map[string]any) { b["subject_variable"] = "no_such_variable" },
		"bound to epoch": func(b map[string]any) {
			b["variables"].(map[string]any)["epoch_var"] = "EPOCH"
			b["subject_variable"] = "epoch_var"
		},
	} {
		t.Run(name, func(t *testing.T) {
			var cp map[string]any
			b, _ := json.Marshal(doc)
			_ = json.Unmarshal(b, &cp)
			for _, x := range cp["outcome_bindings"].([]any) {
				if x.(map[string]any)["capability_id"] == firstPackID("cap.record_investigation_evidence") {
					mutate(x.(map[string]any))
				}
			}
			mutated, _ := json.Marshal(cp)
			o, err := newPackOutcomes(mutated)
			if err != nil {
				return // a pack the loader refuses is as good a refusal
			}
			if _, err := o.For(context.Background(), "ten_aa", firstPackID("cap.record_investigation_evidence")); err == nil {
				t.Fatal("a binding with no usable subject variable was accepted")
			}
		})
	}
}
