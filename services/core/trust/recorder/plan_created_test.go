package recorder_test

// PLN-03 (REQ-PLN-001, REQ-AG-003, REQ-AUD-001, REQ-AUD-002; INV-17, EC-E16; A1956; record-event 4.14; SYNTHETIC): the plan an ALLOW admitted is on the Record, with the declared edges that
// admitted its steps, in the decision's own transaction, between the decision and its grants. The tests use testpg and run in CI.

import (
	"context"
	"errors"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/completeness"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// plannedRequest is an ALLOW of two steps of one plan: open is a declared root, and attach depends on open.
func plannedRequest(t *testing.T) recorder.Request {
	t.Helper()
	b := evaluated(t)
	first, second := step(t), step(t)
	first.PlanStep, second.PlanStep = 0, 1
	first.PlanHash, second.PlanHash = h(10), h(10) // a hash has letters in it, or the Record's payload guard reads it as an account number
	r := request(t, decision(t, decide.Allow, b), b, first, second)
	r.PlanCreated = &recorder.PlanCreated{GraphID: "synth.graph.one", GraphVersion: "1.0.0", IntentNode: "synth.intent.one", Nodes: []string{"open", "attach"},
		Edges: []recorder.PlanEdge{{Step: 1, DependsOn: "open", Node: "attach"}}}
	return r
}

func (w *world) chain(t *testing.T) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(ctx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAnAllowRecordsItsPlanWithTheEdgesThatAdmittedItBeforeItsGrants(t *testing.T) {
	w := newWorld(t)
	r := plannedRequest(t)
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	rows := w.chain(t)
	types := []string{}
	for _, x := range rows {
		types = append(types, x.EventType)
	}
	if !slices.Equal(types, []string{"POLICY_EVALUATED", "DECISION_MADE", "PLAN_CREATED", "GRANT_ISSUED", "GRANT_ISSUED"}) {
		t.Fatalf("events %v; want the decision, its plan, then its grants", types)
	}
	var p contracts.RecordEventV4PlanCreatedPayload
	if rows[2].Payload == nil || p.UnmarshalJSON([]byte(*rows[2].Payload)) != nil {
		t.Fatalf("payload %v does not satisfy the contract", rows[2].Payload)
	}
	want, _ := contracts.EventMinor("PLAN_CREATED")
	if rows[2].WrittenBy != "core-trust" || rows[2].SchemaVersion != want || rows[2].ObjectRef != string(p.PlanId) || p.DecisionId != res.Record.DecisionId {
		t.Errorf("written by %s at %s about %s for %s; want Trust, %s, the plan's own id and the decision %s", rows[2].WrittenBy, rows[2].SchemaVersion, rows[2].ObjectRef, p.DecisionId, want, res.Record.DecisionId)
	}
	for _, g := range res.Grants {
		if g.PlanHash != p.PlanHash {
			t.Errorf("a grant carries the plan hash %s, the event %s", g.PlanHash, p.PlanHash)
		}
	}
	if p.GraphId == nil || *p.GraphId != "synth.graph.one" || p.GraphVersion != "1.0.0" || p.IntentNode != "synth.intent.one" ||
		len(p.Steps) != 2 || p.Steps[0].NodeId != "open" || p.Steps[1].NodeId != "attach" || p.Steps[1].Step != 1 || p.Steps[1].CapabilityId != capability {
		t.Errorf("plan %+v", p)
	}
	if p.AdmittingEdges == nil || len(*p.AdmittingEdges) != 1 || (*p.AdmittingEdges)[0] != (contracts.RecordEventV4PlanCreatedPayloadAdmittingEdgesItem{StepIndex: 1, FromNode: "open", ToNode: "attach"}) {
		t.Errorf("admitting edges %+v; want the one declared edge into step 1", p.AdmittingEdges)
	}
	// A retry of the decision is answered with the stored one: no second plan.
	if _, err := w.write(t, r, true); err != nil || len(w.chain(t)) != 5 {
		t.Errorf("a retry: %v, %d events; want the same five", err, len(w.chain(t)))
	}
}

// Completeness no longer misses the plan, and the reconstruction serves the event with its edges.
func TestTheRecordedPlanSatisfiesCompletenessAndReconstruction(t *testing.T) {
	w := newWorld(t)
	if _, err := w.write(t, plannedRequest(t), true); err != nil {
		t.Fatal(err)
	}
	rep := completeness.Check(w.chain(t), nil)
	if rep.Governed != 1 || len(rep.Incomplete) != 1 || slices.Contains(rep.Incomplete[0].Missing, "PLAN_CREATED") || !slices.Contains(rep.Incomplete[0].Missing, "DISPATCH_ATTEMPTED") {
		t.Fatalf("report %+v; want a governed write that misses only what comes after the grants", rep)
	}
	res, err := reconstruct.BuildWith(ctx(t), w.reader, tenant, "corr_ABC123", reconstruct.Options{Payloads: true})
	if err != nil {
		t.Fatal(err)
	}
	if body := string(res.Body); res.Dropped != 0 || !strings.Contains(body, `"PLAN_CREATED"`) || !strings.Contains(body, `"admitting_edges"`) || !strings.Contains(body, `"from_node":"open"`) {
		t.Errorf("dropped %d; the body does not serve the plan and its edges: %s", res.Dropped, body)
	}
}

func TestADecisionWithNoPlanRecordsNone(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatal(err)
	}
	for _, e := range w.events(t) {
		if strings.HasPrefix(e, "PLAN_CREATED") {
			t.Errorf("a refusal recorded a plan: %s", e)
		}
	}
}

// EC-E16: a crash at the plan's append, at its id, or right after it leaves no decision, no grant and no event.
func TestAPlanThatCannotBeRecordedFailsTheWholeWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		event, plan int
		want        string
	}{
		"the append fails":           {event: 3, want: "append PLAN_CREATED"},
		"the plan has no id":         {plan: 1, want: "plan id"},
		"the next append then fails": {event: 4, want: "append GRANT_ISSUED 0"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			clk := clock.NewManual(epoch)
			w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: tc.event})
			w.w.IDs = &failingIDs{inner: w.w.IDs, prefix: "pln", nth: tc.plan}
			if _, err := w.write(t, plannedRequest(t), true); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want a failure at %q", err, tc.want)
			}
			w.nothingRemains(t, name)
		})
	}
}

// noTx is a transaction nothing may use: a request refused by its shape reaches no statement.
type noTx struct{ pgx.Tx }

func TestAPlanThatIsNotThePlanOfTheStepsIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	w := newWorld(t)
	for name, change := range map[string]func(r *recorder.Request){
		"no step":                               func(r *recorder.Request) { r.Steps, r.DispositionDecisionID = nil, "" },
		"a node too few":                        func(r *recorder.Request) { r.PlanCreated.Nodes = []string{"open"} },
		"steps out of order":                    func(r *recorder.Request) { r.Steps[0].PlanStep, r.Steps[1].PlanStep = 1, 0 },
		"steps of two plans":                    func(r *recorder.Request) { r.Steps[1].PlanHash = h(11) },
		"an edge to no step":                    func(r *recorder.Request) { r.PlanCreated.Edges[0].Step = 2 },
		"an edge before the first step":         func(r *recorder.Request) { r.PlanCreated.Edges[0].Step = -1 },
		"an edge into another node":             func(r *recorder.Request) { r.PlanCreated.Edges[0].Node = "open" },
		"an edge from its own node":             func(r *recorder.Request) { r.PlanCreated.Edges[0].DependsOn = "attach" },
		"a graph version that is not a version": func(r *recorder.Request) { r.PlanCreated.GraphVersion = "one" },
		"a node name with a value in it":        func(r *recorder.Request) { r.PlanCreated.Nodes[0] = "Account 0123456789" },
		"the same edge twice":                   func(r *recorder.Request) { r.PlanCreated.Edges = append(r.PlanCreated.Edges, r.PlanCreated.Edges[0]) },
		"an intent node that is no id":          func(r *recorder.Request) { r.PlanCreated.IntentNode = "" },
		"a graph id that is no id":              func(r *recorder.Request) { r.PlanCreated.GraphID = "Graph 1" },
		"an edge from an unnamed node":          func(r *recorder.Request) { r.PlanCreated.Edges[0].DependsOn = "" },
		"an edge into a third node":             func(r *recorder.Request) { r.PlanCreated.Edges[0].Node = "another_node" },
	} {
		r := plannedRequest(t)
		change(&r)
		c, cancel := context.WithCancel(ctx(t))
		_, err := w.w.Write(c, noTx{}, r)
		cancel()
		if !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: %v, want ErrRequest", name, err)
		}
	}
	w.nothingRemains(t, "refused requests")
}
