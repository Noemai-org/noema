package main

// STM-01 write path, the plan source (A868, A891; REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-14, INV-17, INV-18). There is no plan store: the source recomputes the plan from the
// pack's graph, the decision's pinned policy and the admitted intent at its version, and refuses (fails closed) when the hash differs from the grant's. Every value is SYNTHETIC and
// every name starts with pls.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/planner"
	execreg "github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	plsTenant   = "ten_synthetic1"
	plsDecision = "dec_synthetic1"
	plsIntent   = "int_synthetic1"
	plsNode     = "synthetic.node"
	plsPolicy   = "synthetic.policy@1.0.0"
	plsPack     = "synthetic.pack@1.0.0"
	plsHash     = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
)

type plsInputs struct {
	in  planInputs
	got [2]string
}

func (f *plsInputs) Inputs(_ context.Context, tenantID, decisionID string) (planInputs, error) {
	f.got = [2]string{tenantID, decisionID}
	return f.in, nil
}

type plsGraphs struct {
	g   trustport.PlanGraph
	req intake.PlanRequest
}

func (f *plsGraphs) Graph(_ context.Context, r intake.PlanRequest) (trustport.PlanGraph, error) {
	f.req = r
	return f.g, nil
}

type plsFacts struct {
	f  planStepFacts
	id string
}

func (f *plsFacts) StepFacts(_ context.Context, capabilityID string) (planStepFacts, error) {
	f.id = capabilityID
	return f.f, nil
}

type plsWorld struct {
	src    planSource
	inputs *plsInputs
	graphs *plsGraphs
	facts  *plsFacts
	grant  controller.Grant
	capID  string
}

func plsDeadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// plsWorldOf builds a source over the real pack's registry, one step of the first allowed capability, and a grant that names exactly the plan the graph gives.
func plsWorldOf(t *testing.T) *plsWorld {
	t.Helper()
	reg, err := decPack(t).Registry()
	if err != nil {
		t.Fatal(err)
	}
	var capID string
	for _, id := range reg.IDs() {
		if reg.Registered(id) {
			capID = id
			break
		}
	}
	if capID == "" {
		t.Fatal("the pack registers no allowed capability")
	}
	graph := trustport.PlanGraph{GraphVersion: "1.0.0", Steps: []trustport.PlanGraphStep{{NodeID: "step_a", CapabilityID: capID, TargetRef: "synthetic.kind:txn_synth1",
		Params: map[string]any{"p_str": "lit", "p_int": int64(7), "p_bool": true}}}}
	built, err := planner.New(reg, graph.GraphVersion, plsNode, []planner.StepSpec{{NodeID: "step_a", CapabilityID: capID, Params: graph.Steps[0].Params}})
	if err != nil {
		t.Fatal(err)
	}
	planHash, err := built.Hash()
	if err != nil {
		t.Fatal(err)
	}
	paramsHash, err := crypto.HashOf(graph.Steps[0].Params)
	if err != nil {
		t.Fatal(err)
	}
	w := &plsWorld{capID: capID,
		inputs: &plsInputs{in: planInputs{Outcome: "ALLOW", PolicyVersion: plsPolicy, PackVersion: plsPack, IntentID: plsIntent, IntentVersion: 2, IntentHash: plsHash, IntentNode: plsNode, CorrelationID: "cor_synthetic1", Capabilities: []string{capID}}},
		graphs: &plsGraphs{g: graph},
		facts:  &plsFacts{f: planStepFacts{AdapterExists: true, Conditional: true, TimeoutMS: 2000, KeyFields: controller.KeyFields{TransactionID: "txn_synth1", LogicalAction: "synthetic.action"}}},
		grant: controller.Grant{TenantID: plsTenant, DecisionID: plsDecision, CapabilityID: capID, PlanHash: planHash, PlanStep: 0, ParamsHash: paramsHash, IntentHash: plsHash, PolicyVersion: plsPolicy, PackVersion: plsPack,
			CorrelationID: "cor_synthetic1"}}
	w.src = planSource{Inputs: w.inputs, Graphs: w.graphs, Registry: reg, Facts: w.facts}
	return w
}

// The source gives Execution the plan step it recomputed, with the values the controller binds the grant to (E5).
func TestThePlanSourceRecomputesTheStepTheGrantNames(t *testing.T) {
	w := plsWorldOf(t)
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil {
		t.Fatal(err)
	}
	want := controller.PlanStep{PlanHash: w.grant.PlanHash, Step: 0, CapabilityID: w.capID, Registered: true, AdapterExists: true, Conditional: true, TimeoutMS: 2000,
		Params: map[string]any{"p_str": "lit", "p_int": int64(7), "p_bool": true}, KeyFields: controller.KeyFields{TransactionID: "txn_synth1", LogicalAction: "synthetic.action"}}
	if !reflect.DeepEqual(step, want) {
		t.Errorf("step %+v; want %+v", step, want)
	}
	h, err := crypto.HashOf(step.Params)
	if err != nil || h != w.grant.ParamsHash {
		t.Errorf("params hash %q (%v); the grant names %q", h, err, w.grant.ParamsHash)
	}
	if w.inputs.got != [2]string{plsTenant, plsDecision} {
		t.Errorf("inputs read for %v; want the grant's own tenant and decision", w.inputs.got)
	}
	r := w.graphs.req
	if r.TenantID != plsTenant || r.IntentID != plsIntent || r.IntentVersion != 2 || r.IntentHash != plsHash || r.IntentNode != plsNode || !r.WriteRequired || !reflect.DeepEqual(r.Capabilities, []string{w.capID}) {
		t.Errorf("plan request %+v; want the decision's own intent at its version, a write, and the grant's one capability", r)
	}
	if w.facts.id != w.capID {
		t.Errorf("step facts read for %q; want %q", w.facts.id, w.capID)
	}
}

// A868: a plan whose hash is not the grant's is refused, and no step is returned. A stored plan could be edited; a recomputed one can only differ because an input did.
func TestAPlanThatHashesDifferentlyIsRefusedWithNoStep(t *testing.T) {
	w := plsWorldOf(t)
	w.grant.PlanHash = "sha256:00000000000000000000000000000000000000000000000000000000000000ff"
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
		t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
	}
}

// The grant and the decision must agree on everything the plan depends on: the outcome, the pinned policy version, the pack version, the intent hash and a non-empty correlation id (INV-03, INV-17; A956).
func TestTheDecisionsPinsMustBeTheGrantsAndTheOutcomeAnAllow(t *testing.T) {
	cases := map[string]func(w *plsWorld){
		"the outcome is a refusal":      func(w *plsWorld) { w.inputs.in.Outcome = "REJECT" },
		"the outcome is a confirmation": func(w *plsWorld) { w.inputs.in.Outcome = "CONFIRM" },
		"the outcome is empty":          func(w *plsWorld) { w.inputs.in.Outcome = "" },
		"the policy version is another": func(w *plsWorld) { w.inputs.in.PolicyVersion = "synthetic.policy@1.0.1" },
		"the grant names no policy":     func(w *plsWorld) { w.grant.PolicyVersion = "" },
		"the pack version is another":   func(w *plsWorld) { w.inputs.in.PackVersion = "synthetic.pack@1.0.1" },
		"the grant names no pack":       func(w *plsWorld) { w.grant.PackVersion = "" },
		"the intent hash is another": func(w *plsWorld) {
			w.inputs.in.IntentHash = "sha256:00000000000000000000000000000000000000000000000000000000000000aa"
		},
		"the grant names no intent":         func(w *plsWorld) { w.grant.IntentHash = "" },
		"the decision has no intent":        func(w *plsWorld) { w.inputs.in.IntentID = "" },
		"the decision has no intent hash":   func(w *plsWorld) { w.inputs.in.IntentHash = ""; w.grant.IntentHash = "" },
		"the intent has no version":         func(w *plsWorld) { w.inputs.in.IntentVersion = 0 },
		"neither names a policy":            func(w *plsWorld) { w.inputs.in.PolicyVersion = ""; w.grant.PolicyVersion = "" },
		"neither names a pack":              func(w *plsWorld) { w.inputs.in.PackVersion = ""; w.grant.PackVersion = "" },
		"the correlation is another":        func(w *plsWorld) { w.grant.CorrelationID = "cor_synthetic2" },
		"the grant names no correlation":    func(w *plsWorld) { w.grant.CorrelationID = "" },
		"neither names a correlation":       func(w *plsWorld) { w.grant.CorrelationID = ""; w.inputs.in.CorrelationID = "" },
		"the decision names no correlation": func(w *plsWorld) { w.inputs.in.CorrelationID = "" },
		"the intent has no node":            func(w *plsWorld) { w.inputs.in.IntentNode = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := plsWorldOf(t)
			mutate(w)
			step, err := w.src.Plan(plsDeadline(t), w.grant)
			if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
				t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
			}
			if w.graphs.req.IntentID != "" {
				t.Errorf("the graph was read for %+v after the pins were refused", w.graphs.req)
			}
		})
	}
}

// The step the grant names must be a step of the recomputed plan and name the grant's capability.
func TestTheGrantsStepMustBeTheRecomputedPlansOwn(t *testing.T) {
	for name, mutate := range map[string]func(w *plsWorld){
		"a step past the plan": func(w *plsWorld) { w.grant.PlanStep = 1 },
		"a negative step":      func(w *plsWorld) { w.grant.PlanStep = -1 },
		"another capability":   func(w *plsWorld) { w.grant.CapabilityID = w.capID + "_other" },
		"another params hash": func(w *plsWorld) {
			w.grant.ParamsHash = "sha256:00000000000000000000000000000000000000000000000000000000000000ee"
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := plsWorldOf(t)
			mutate(w)
			step, err := w.src.Plan(plsDeadline(t), w.grant)
			if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
				t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
			}
		})
	}
}

// A part that is not wired stops the step and is named (fail closed). The cases that made a reader fail by setting an `err` on a fake port are gone (AGENT-12: no mocked failure mode;
// Codex P1 on this PR, as A731 ruled on noema#1219): a reader that fails when it is asked has no honest test in this PR, and is covered by a real reader fault in the PR that builds the reader.
func TestAMissingPartIsNamedAndStopsTheStep(t *testing.T) {
	for name, mutate := range map[string]func(s *planSource){
		"no inputs":   func(s *planSource) { s.Inputs = nil },
		"no graphs":   func(s *planSource) { s.Graphs = nil },
		"no registry": func(s *planSource) { s.Registry = nil },
		"no facts":    func(s *planSource) { s.Facts = nil },
	} {
		t.Run(name, func(t *testing.T) {
			w := plsWorldOf(t)
			mutate(&w.src)
			if _, err := w.src.Plan(plsDeadline(t), w.grant); !errors.Is(err, ledger.ErrBinderNotWired) {
				t.Errorf("Plan error = %v; want ErrBinderNotWired", err)
			}
		})
	}
	t.Run("no deadline", func(t *testing.T) {
		w := plsWorldOf(t)
		if _, err := w.src.Plan(t.Context(), w.grant); err == nil {
			t.Error("Plan without a context deadline succeeded")
		}
	})
	t.Run("a grant of no tenant", func(t *testing.T) {
		w := plsWorldOf(t)
		w.grant.TenantID = ""
		if _, err := w.src.Plan(plsDeadline(t), w.grant); !errors.Is(err, errPlanRefused) {
			t.Errorf("Plan error = %v; want errPlanRefused", err)
		}
	})
}

// INV-18: a capability the registry holds as prohibited has no plan, so the source gives no step for it even when a grant names it.
func TestAProhibitedCapabilityHasNoPlanStep(t *testing.T) {
	w := plsWorldOf(t)
	reg := w.src.Registry
	prohibited := reg.Prohibited()
	if len(prohibited) == 0 {
		t.Skip("the synthetic pack declares no prohibited capability")
	}
	w.graphs.g.Steps[0].CapabilityID = prohibited[0]
	w.grant.CapabilityID = prohibited[0]
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	var re *execreg.Error
	if err == nil || !reflect.DeepEqual(step, controller.PlanStep{}) || !(errors.Is(err, errPlanRefused) || errors.As(err, &re)) {
		t.Errorf("Plan = %+v, %v; want a refusal and no step", step, err)
	}
}

// A917, A868: the plan is recomputed from the inputs stored with the decision, so the planner is asked for the capabilities that could run at that evaluation and is given the policy params and the
// facts the decision planned with, and from nowhere else (A363).
func TestThePlannerIsGivenTheInputsStoredWithTheDecision(t *testing.T) {
	w := plsWorldOf(t)
	w.inputs.in.Capabilities = []string{w.capID, "synthetic.second_capability"} // a first evaluation can name several; the plan is recomputed over all of them
	w.inputs.in.PolicyParams = map[string]map[string]string{w.capID: {"limit_class": "standard"}}
	w.inputs.in.Facts = map[string]string{"case_id": "case_synth1"}
	if _, err := w.src.Plan(plsDeadline(t), w.grant); err != nil {
		t.Fatal(err)
	}
	r := w.graphs.req
	if !reflect.DeepEqual(r.Capabilities, w.inputs.in.Capabilities) || !reflect.DeepEqual(r.PolicyParams, w.inputs.in.PolicyParams) || !reflect.DeepEqual(r.Facts, w.inputs.in.Facts) {
		t.Errorf("plan request %+v; want the stored capabilities, policy params and facts", r)
	}
}

// A1012 (C2's read of the red tests, P2 4; A917, A363): the planner is asked for the capabilities the decision stored, in the order it stored them, and not for the grant's alone. The decision
// stored `[other, grant's]` and the grant names the second step; the request carries both in that order, and the step the source returns is the grant's own, at index 1.
func TestThePlannerIsAskedForAllTheStoredCapabilitiesInTheirOrderAndTheGrantIsAtStepOne(t *testing.T) {
	w := plsWorldOf(t)
	reg, err := decPack(t).Registry()
	if err != nil {
		t.Fatal(err)
	}
	var other string
	for _, id := range reg.IDs() {
		if reg.Registered(id) && id != w.capID {
			other = id
			break
		}
	}
	if other == "" {
		t.Skip("the pack registers one allowed capability only")
	}
	params := w.graphs.g.Steps[0].Params
	w.graphs.g = trustport.PlanGraph{GraphVersion: "1.0.0", Steps: []trustport.PlanGraphStep{
		{NodeID: "step_a", CapabilityID: other, TargetRef: "synthetic.kind:txn_synth1", Params: params},
		{NodeID: "step_b", CapabilityID: w.capID, TargetRef: "synthetic.kind:txn_synth1", Params: params}}}
	built, err := planner.New(reg, "1.0.0", plsNode, []planner.StepSpec{{NodeID: "step_a", CapabilityID: other, Params: params}, {NodeID: "step_b", CapabilityID: w.capID, Params: params}})
	if err != nil {
		t.Fatal(err)
	}
	if w.grant.PlanHash, err = built.Hash(); err != nil {
		t.Fatal(err)
	}
	w.grant.PlanStep = 1
	w.inputs.in.Capabilities = []string{other, w.capID}
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if step.Step != 1 || step.CapabilityID != w.capID {
		t.Errorf("step %d of %q; want the grant's own, step 1 of %q", step.Step, step.CapabilityID, w.capID)
	}
	if got := w.graphs.req.Capabilities; !reflect.DeepEqual(got, []string{other, w.capID}) {
		t.Errorf("the planner was asked for %v; want [%s %s], the stored list in its order", got, other, w.capID)
	}
}

// A917: a missing input refuses. A decision with no stored capabilities, a stored capability that is empty, or one that is not the grant's capability gives no plan and the graph is not read.
func TestMissingStoredPlanInputsRefuseTheStepWithoutReadingTheGraph(t *testing.T) {
	cases := map[string]func(w *plsWorld){
		"no stored capabilities":              func(w *plsWorld) { w.inputs.in.Capabilities = nil },
		"an empty list of capabilities":       func(w *plsWorld) { w.inputs.in.Capabilities = []string{} },
		"an empty capability":                 func(w *plsWorld) { w.inputs.in.Capabilities = []string{""} },
		"the grant's capability is not there": func(w *plsWorld) { w.inputs.in.Capabilities = []string{"synthetic.other_capability"} },
		"a stored capability twice":           func(w *plsWorld) { w.inputs.in.Capabilities = []string{w.capID, w.capID} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := plsWorldOf(t)
			mutate(w)
			step, err := w.src.Plan(plsDeadline(t), w.grant)
			if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
				t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
			}
			if w.graphs.req.IntentID != "" {
				t.Errorf("the graph was read for %+v after the stored inputs were refused", w.graphs.req)
			}
		})
	}
}

// plsGoverned is the `governed_write` of a valid capability-descriptor.v3 fixture (SYNTHETIC), decoded through the contract's own decoder.
func plsGoverned(t *testing.T, fixture string) *contracts.CapabilityDescriptorV3GovernedWrite {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/capability-descriptor.v3/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		GovernedWrite json.RawMessage `json:"governed_write"`
	}
	if err := json.Unmarshal(raw, &d); err != nil || len(d.GovernedWrite) == 0 {
		t.Fatalf("%s holds no governed_write: %v", fixture, err)
	}
	var g contracts.CapabilityDescriptorV3GovernedWrite
	if err := json.Unmarshal(d.GovernedWrite, &g); err != nil {
		t.Fatal(err)
	}
	return &g
}

// A984 (A943, A890; INV-37; REQ-CAP-006): the step is a governed write exactly when the capability's descriptor v3 declares `governed_write`, whatever its archetype, and the source fills
// PlanStep.GovernedWrite from that declaration. Execution's E5 then refuses a grant with no slot (A943). A descriptor that declares none leaves the flag false.
func TestTheStepIsAGovernedWriteExactlyWhenTheDescriptorDeclaresOne(t *testing.T) {
	for _, fixture := range []string{"governed_compensating.json", "governed_containment.json", "governed_guarded_update.json"} {
		t.Run(fixture, func(t *testing.T) {
			w := plsWorldOf(t)
			w.facts.f.Governed, w.facts.f.GovernedWrite = plsGoverned(t, fixture), true
			step, err := w.src.Plan(plsDeadline(t), w.grant)
			if err != nil || !step.GovernedWrite {
				t.Errorf("Plan = %+v, %v; want a governed write", step, err)
			}
		})
	}
	w := plsWorldOf(t)
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil || step.GovernedWrite {
		t.Errorf("a descriptor with no governed_write: Plan = %+v, %v; want a step that is not a governed write", step, err)
	}
}

// EXE-15 (REQ-EXE-010; INV-03): the step carries the connector and command the descriptor's adapter_binding names and the descriptor's own `min_connector_tier`, so the Controller's tier gate reads
// the qualification of exactly that command at exactly the declared floor. Nothing is defaulted here: a descriptor with no governed_write gives a step with no floor.
func TestTheStepCarriesTheConnectorBindingAndTheDescriptorsMinimumTier(t *testing.T) {
	for fixture, want := range map[string]string{"governed_compensating.json": "", "governed_containment.json": "", "governed_guarded_update.json": ""} {
		g := plsGoverned(t, fixture)
		want = string(g.MinConnectorTier)
		if want != "A" && want != "B" && want != "C" {
			t.Fatalf("%s: fixture tier %q", fixture, want)
		}
		w := plsWorldOf(t)
		w.facts.f.Governed, w.facts.f.GovernedWrite = g, true
		w.facts.f.ConnectorRef, w.facts.f.ConnectorCommand = "x-conn", "x.cmd.create_case"
		step, err := w.src.Plan(plsDeadline(t), w.grant)
		if err != nil || step.ConnectorRef != "x-conn" || step.ConnectorCommand != "x.cmd.create_case" || step.MinConnectorTier != want {
			t.Errorf("%s: Plan = %+v, %v; want the binding and the floor %q", fixture, step, err, want)
		}
	}
	w := plsWorldOf(t)
	w.facts.f.ConnectorRef, w.facts.f.ConnectorCommand = "x-conn", "x.cmd.create_case"
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil || step.GovernedWrite || step.MinConnectorTier != "" {
		t.Errorf("a step that is not a governed write: Plan = %+v, %v; want no floor", step, err)
	}
}

// A984: a step whose descriptor declares `governed_write` while its flag is false is refused, and so is a flag with no declaration. Either could let a governed write skip the slot or
// a plain write take one. No step is returned.
func TestADescriptorAndItsGovernedWriteFlagMustAgree(t *testing.T) {
	for name, set := range map[string]func(f *planStepFacts){
		"a declaration and a false flag": func(f *planStepFacts) {
			f.Governed, f.GovernedWrite = plsGoverned(t, "governed_guarded_update.json"), false
		},
		"a flag and no declaration": func(f *planStepFacts) { f.Governed, f.GovernedWrite = nil, true },
	} {
		t.Run(name, func(t *testing.T) {
			w := plsWorldOf(t)
			set(&w.facts.f)
			step, err := w.src.Plan(plsDeadline(t), w.grant)
			if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
				t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
			}
		})
	}
}

// A graph the planner cannot plan is a refusal, never a step: the graph here names a capability the pack does not register, so the real planner refuses it (no error is injected).
func TestAGraphTheRealPlannerCannotPlanIsARefusal(t *testing.T) {
	w := plsWorldOf(t)
	w.graphs.g.Steps[0].CapabilityID = "synthetic.not_in_the_pack"
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(step, controller.PlanStep{}) {
		t.Errorf("Plan = %+v, %v; want errPlanRefused and no step", step, err)
	}
}

// A1207 (5): the step carries the descriptor's revalidation reads in the order the pack declares them, so the controller names the first changed fact in that order. The slice is copied, never shared.
func TestTheStepCarriesTheDescriptorsRevalidationReadsInDeclaredOrder(t *testing.T) {
	w := plsWorldOf(t)
	w.facts.f.RevalidationReads = []string{"case_status", "existing_complaint_reference"}
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil || len(step.RevalidationReads) != 2 || step.RevalidationReads[0] != "case_status" || step.RevalidationReads[1] != "existing_complaint_reference" {
		t.Fatalf("Plan = %+v, %v; want the reads in declared order", step, err)
	}
	step.RevalidationReads[0] = "changed"
	if w.facts.f.RevalidationReads[0] != "case_status" {
		t.Fatal("the step shares the descriptor's slice")
	}
}
