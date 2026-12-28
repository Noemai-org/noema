package trustport_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/planner"
	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// SYNTHETIC fixtures only (AGENT-25). Proves REQ-TRU-009; INV-03, INV-16, INV-17, INV-18 (ruling A205 Q3, relayed, not yet committed).

var plannerHashRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type plannerGraphs struct {
	g   trustport.PlanGraph
	err error
	got []intake.PlanRequest
}

func (f *plannerGraphs) Graph(_ context.Context, r intake.PlanRequest) (trustport.PlanGraph, error) {
	f.got = append(f.got, r)
	g := f.g
	if g.Roots == nil { // a test that says nothing of the graph's shape gets a graph that declares its steps as a chain
		for i, s := range g.Steps {
			if i == 0 {
				g.Roots = []string{s.NodeID}
				continue
			}
			g.Edges = append(g.Edges, planner.Edge{NodeID: s.NodeID, DependsOn: g.Steps[i-1].NodeID})
		}
	}
	return g, f.err
}

func plannerRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	b, err := os.ReadFile("../../../../../packs/fixtures/workitems/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry.Load(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func plannerSteps() []trustport.PlanGraphStep {
	return []trustport.PlanGraphStep{
		{NodeID: "lookup_transaction", CapabilityID: "fin.cap.lookup_transaction", TargetRef: "fin.transaction:TX1", Params: map[string]any{"transaction_id": "txn_01"}},
		{NodeID: "create_escalation_case", CapabilityID: "fin.cap.create_escalation_case", TargetRef: "fin.transaction:TX1", Params: map[string]any{"owner_queue": "DISPUTES", "priority": int64(2)}},
	}
}

func plannerReq(write bool) intake.PlanRequest {
	return intake.PlanRequest{TenantID: "ten_1", CorrelationID: "cor_1", IntentID: "int_1", IntentVersion: 1, IntentHash: "sha256:" + "a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0",
		IntentNode: "dispute_transaction", WriteRequired: write}
}

func plannerWith(t *testing.T, g *plannerGraphs) trustport.PlannerAdapter {
	return trustport.PlannerAdapter{Registry: plannerRegistry(t), Graphs: g}
}

func TestPlannerWriteGivesStepsInOrderWithTheHash(t *testing.T) {
	g := &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()}}
	p, err := plannerWith(t, g).Plan(context.Background(), plannerReq(true))
	if err != nil {
		t.Fatal(err)
	}
	if !plannerHashRe.MatchString(p.Hash) || len(p.Steps) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	if p.Steps[0].CapabilityID != "fin.cap.lookup_transaction" || p.Steps[1].CapabilityID != "fin.cap.create_escalation_case" || p.Steps[1].TargetRef != "fin.transaction:TX1" {
		t.Fatalf("steps = %+v", p.Steps)
	}
	for _, s := range p.Steps {
		if !plannerHashRe.MatchString(s.ParamsHash) {
			t.Fatalf("params hash %q", s.ParamsHash)
		}
	}
	if p.Steps[0].ParamsHash == p.Steps[1].ParamsHash {
		t.Fatal("different params, same hash")
	}
	if len(g.got) != 1 || g.got[0].IntentNode != "dispute_transaction" {
		t.Fatalf("graph asked with %+v", g.got)
	}
}

func TestPlannerHashIsThePlannersOwn(t *testing.T) {
	reg := plannerRegistry(t)
	specs := []planner.StepSpec{{NodeID: "lookup_transaction", CapabilityID: "fin.cap.lookup_transaction", Params: map[string]any{"transaction_id": "txn_01"}}}
	want, err := planner.New(reg, "1.0.0", "dispute_transaction", specs)
	if err != nil {
		t.Fatal(err)
	}
	wantHash, _ := want.Hash()
	g := &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()[:1]}}
	p, err := plannerWith(t, g).Plan(context.Background(), plannerReq(true))
	if err != nil || p.Hash != wantHash {
		t.Fatalf("hash %q want %q err %v", p.Hash, wantHash, err)
	}
}

func TestPlannerReadHasNoStepsAndAHash(t *testing.T) {
	g := &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()}}
	p, err := plannerWith(t, g).Plan(context.Background(), plannerReq(false))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Steps) != 0 || !plannerHashRe.MatchString(p.Hash) {
		t.Fatalf("plan = %+v", p)
	}
	w, err := plannerWith(t, g).Plan(context.Background(), plannerReq(true))
	if err != nil || w.Hash == p.Hash {
		t.Fatalf("a read and a write share a hash: %q err %v", p.Hash, err)
	}
}

func TestPlannerIsDeterministic(t *testing.T) {
	g := &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()}}
	a, errA := plannerWith(t, g).Plan(context.Background(), plannerReq(true))
	b, errB := plannerWith(t, g).Plan(context.Background(), plannerReq(true))
	if errA != nil || errB != nil || a.Hash != b.Hash {
		t.Fatalf("%q %q %v %v", a.Hash, b.Hash, errA, errB)
	}
	r1, _ := plannerWith(t, g).Plan(context.Background(), plannerReq(false))
	r2, _ := plannerWith(t, g).Plan(context.Background(), plannerReq(false))
	if r1.Hash == "" || r1.Hash != r2.Hash {
		t.Fatalf("read hashes %q %q", r1.Hash, r2.Hash)
	}
}

func TestPlannerRefusesWhatCannotBePlanned(t *testing.T) {
	step := func(id string) []trustport.PlanGraphStep {
		return []trustport.PlanGraphStep{{NodeID: "n1", CapabilityID: id, TargetRef: "fin.transaction:TX1", Params: map[string]any{}}}
	}
	cases := map[string]trustport.PlanGraph{
		"unregistered": {GraphVersion: "1.0.0", Steps: step("fin.cap.does_not_exist")},
		"prohibited":   {GraphVersion: "1.0.0", Steps: step("fin.cap.transfer_funds")},
		"float param":  {GraphVersion: "1.0.0", Steps: []trustport.PlanGraphStep{{NodeID: "n1", CapabilityID: "fin.cap.lookup_transaction", TargetRef: "x", Params: map[string]any{"a": 1.5}}}},
		"no steps":     {GraphVersion: "1.0.0"},
		"no version":   {Steps: plannerSteps()},
		"a cycle":      {GraphVersion: "1.0.0", Steps: append(plannerSteps(), plannerSteps()[0])},
	}
	for name, graph := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := plannerWith(t, &plannerGraphs{g: graph}).Plan(context.Background(), plannerReq(true))
			if !errors.Is(err, intake.ErrPlanInvalid) || p.Hash != "" || len(p.Steps) != 0 {
				t.Fatalf("plan %+v err %v", p, err)
			}
		})
	}
}

func TestPlannerGraphRefusalIsPlanInvalidAndOtherErrorsAreNot(t *testing.T) {
	_, err := plannerWith(t, &plannerGraphs{err: trustport.ErrPlanGraphInvalid}).Plan(context.Background(), plannerReq(true))
	if !errors.Is(err, intake.ErrPlanInvalid) {
		t.Fatalf("err = %v", err)
	}
	boom := errors.New("graph store down")
	_, err = plannerWith(t, &plannerGraphs{err: boom}).Plan(context.Background(), plannerReq(false))
	if !errors.Is(err, boom) || errors.Is(err, intake.ErrPlanInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestPlannerErrorThatIsNotARefusalIsADependencyFailure(t *testing.T) {
	boom := errors.New("planner exploded")
	a := plannerWith(t, &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()}})
	a.Build = func(*registry.Registry, planner.PathRequest) (planner.Plan, error) {
		return planner.Plan{}, boom
	}
	_, err := a.Plan(context.Background(), plannerReq(true))
	if !errors.Is(err, boom) || errors.Is(err, intake.ErrPlanInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestPlannerIsNotConfiguredWithoutItsParts(t *testing.T) {
	g := &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: plannerSteps()}}
	for name, a := range map[string]trustport.PlannerAdapter{
		"no registry": {Graphs: g},
		"no graphs":   {Registry: plannerRegistry(t)},
	} {
		if _, err := a.Plan(context.Background(), plannerReq(true)); !errors.Is(err, trustport.ErrConfig) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

func TestPlannerReadWithoutAGraphVersionIsInvalidAndTheReadHashIsTheEmptyPlanDocument(t *testing.T) {
	if _, err := plannerWith(t, &plannerGraphs{g: trustport.PlanGraph{Steps: plannerSteps()}}).Plan(context.Background(), plannerReq(false)); !errors.Is(err, intake.ErrPlanInvalid) {
		t.Fatalf("err = %v", err)
	}
	want, err := crypto.HashOf(contracts.PlanV1{SchemaVersion: "1.0", GraphVersion: "1.0.0", IntentNode: "dispute_transaction", Steps: []contracts.PlanV1StepsItem{}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plannerWith(t, &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0"}}).Plan(context.Background(), plannerReq(false))
	if err != nil || p.Hash != want {
		t.Fatalf("hash %q want %q err %v", p.Hash, want, err)
	}
}

func TestPlannerHashCoversThePredicatesOfTheGraph(t *testing.T) {
	a, b := plannerSteps(), plannerSteps()
	b[0].Preconditions = []string{"true"}
	pa, errA := plannerWith(t, &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: a}}).Plan(context.Background(), plannerReq(true))
	pb, errB := plannerWith(t, &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: b}}).Plan(context.Background(), plannerReq(true))
	if errA != nil || errB != nil || pa.Hash == pb.Hash {
		t.Fatalf("%q %q %v %v", pa.Hash, pb.Hash, errA, errB)
	}
}

type priorityMagnitudes struct{ capability string }

func (m priorityMagnitudes) MagnitudeOf(id string) (string, string, bool) {
	return "priority", "UNIT", id == m.capability
}

// TestPlannerConvertsMagnitudeTextOnlyFromPlainDecimalDigits proves A1325 item 2 (REQ-CAP-006): a fact reaches the plan as text and the schema wants an integer; the planner converts
// plain decimal digit text and refuses every other form, so the case is not planned.
func TestPlannerConvertsMagnitudeTextOnlyFromPlainDecimalDigits(t *testing.T) {
	steps := plannerSteps()
	capability := steps[1].CapabilityID
	plan := func(text any) (intake.Plan, error) {
		s := plannerSteps()
		s[1].Params["priority"] = text
		a := trustport.PlannerAdapter{Registry: plannerRegistry(t), Graphs: &plannerGraphs{g: trustport.PlanGraph{GraphVersion: "1.0.0", Steps: s}}, Magnitudes: priorityMagnitudes{capability}}
		return a.Plan(context.Background(), plannerReq(true))
	}
	got, err := plan("2")
	if err != nil || got.Steps[1].Magnitude == nil || got.Steps[1].Magnitude.Value != 2 || got.Steps[1].Magnitude.Unit != "UNIT" {
		t.Fatalf("plain digits: %+v %v", got.Steps, err)
	}
	same, err := plan(int64(2))
	if err != nil || same.Hash != got.Hash {
		t.Fatalf("a number and its digit text plan to one hash: %v", err)
	}
	for name, text := range map[string]string{
		"sign": "+2", "negative": "-2", "point": "2.0", "separator": "2,000", "underscore": "2_0", "space": " 2", "trailing": "2 ", "leading zero": "02", "zero": "0",
		"leading garbage": "x2", "overflow": "99999999999999999999999", "empty": "", "exponent": "2e3", "hex": "0x2", "non ascii digit": "٢",
	} {
		if _, err := plan(text); !errors.Is(err, intake.ErrPlanInvalid) {
			t.Errorf("%s: %q must be refused as an invalid plan, got %v", name, text, err)
		}
	}
}

// PLN-03, REQ-AG-003: the planner refuses steps that are not a path of the graph as an invalid plan and names why; a step the pack lists before the one it depends on is planned after it, and
// keeps its own target.
func TestPlannerHoldsTheStepsToTheGraph(t *testing.T) {
	s := plannerSteps()
	s[1].TargetRef += "2"
	edge := []planner.Edge{{NodeID: s[1].NodeID, DependsOn: s[0].NodeID}}
	g := trustport.PlanGraph{GraphVersion: "1.0.0", Roots: []string{s[0].NodeID}, Edges: edge, Steps: s}
	want, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(true))
	if err != nil {
		t.Fatal(err)
	}
	g.Steps = []trustport.PlanGraphStep{s[1], s[0]}
	got, err := plannerWith(t, &plannerGraphs{g: g}).Plan(context.Background(), plannerReq(true))
	if err != nil || got.Hash != want.Hash || got.Steps[0].TargetRef != s[0].TargetRef || got.Steps[1].TargetRef != s[1].TargetRef {
		t.Errorf("listed child first: %+v, %v; want the plan %+v", got, err, want)
	}
	noEdge, hole := g, g
	noEdge.Edges = []planner.Edge{}
	hole.Steps = s[1:]
	for name, bad := range map[string]trustport.PlanGraph{"a missing edge": noEdge, "a dependency that is not planned": hole} {
		p, err := plannerWith(t, &plannerGraphs{g: bad}).Plan(context.Background(), plannerReq(true))
		var why interface{ PlanReason() string }
		if !errors.Is(err, intake.ErrPlanInvalid) || !errors.Is(err, planner.ErrNotAPath) || !errors.As(err, &why) || why.PlanReason() != "not_a_path" || p.Hash != "" || len(p.Steps) != 0 {
			t.Errorf("%s: plan %+v, %v; want ErrPlanInvalid named not_a_path", name, p, err)
		}
	}
	r := plannerReq(true)
	r.Continuation = true // A1258: the step before it has run
	if p, err := plannerWith(t, &plannerGraphs{g: hole}).Plan(context.Background(), r); err != nil || len(p.Steps) != 1 {
		t.Errorf("a continuation of the later step: %+v, %v; want one step", p, err)
	}
}
