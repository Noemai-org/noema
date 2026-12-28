package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// A1303, REQ-PLN-002, REQ-EXE-002: the plan of the pack's create step carries the admitted intent's id and epoch as its `created_by_intent` and `epoch` params, from the plan request's facts and nowhere
// else; without the epoch fact the step is not plannable. The pack is the frozen one with work items: the shipped pack has no create step (A2309). Every value is SYNTHETIC.

type cpIntents struct {
	node  string
	slots map[string]plangraphs.SlotValue
}

func (c cpIntents) Slots(_ context.Context, tenant, intent string, version int) (plangraphs.IntentSlots, error) {
	return plangraphs.IntentSlots{TenantID: tenant, IntentID: intent, Version: version, IntentNode: c.node, IntentHash: "sha256:" + strings.Repeat("a", 64), TargetRef: "txn_synth0001", Slots: c.slots}, nil
}

func TestThePlanOfTheCreateStepCarriesTheIntentIDAndEpochFromTheFacts(t *testing.T) {
	pack, err := workItemsSource(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := pack.NodePlans()
	if err != nil {
		t.Fatal(err)
	}
	var node, step string
	var np trustpack.NodePlan
	for id, p := range plans {
		for _, s := range p.Steps {
			if strings.HasSuffix(s.CapabilityID, "create_escalation_case") {
				node, np, step = id, p, s.CapabilityID
			}
		}
	}
	if step == "" {
		t.Fatal("the pack has no create step")
	}
	slots := map[string]plangraphs.SlotValue{}
	for _, s := range np.Slots {
		switch s.Type {
		case "Resource":
			slots[s.Name] = plangraphs.SlotValue{Resolved: true, Value: s.ResourceKind + ":txn_synth0001", Kind: plangraphs.SlotKindResource, ResourceKind: s.ResourceKind}
		case "Reference":
			for _, st := range np.Steps {
				for _, p := range st.Params {
					if p.HasMap && p.MapFrom == s.Name {
						for k := range p.MapValues {
							slots[s.Name] = plangraphs.SlotValue{Resolved: true, Value: k, Kind: plangraphs.SlotKindReference}
							break
						}
					}
				}
			}
		}
	}
	adapter := plangraphs.Adapter{Pack: packPlanGraphs{plans: plans}, Intents: cpIntents{node: node, slots: slots}, MaxTextBytes: 256}
	req := intake.PlanRequest{TenantID: "ten_synth01", CorrelationID: "corr_synth0001", IntentID: "int_synth0001", IntentVersion: 1, IntentHash: "sha256:" + strings.Repeat("a", 64), IntentNode: node,
		WriteRequired: true, Capabilities: []string{step}}

	with := plangraphs.PlanContext{Runnable: []string{step}, Facts: map[string]string{intake.IntentIDFact: "int_synth0001", intake.ResolutionEpochFact: "3"}}
	g, err := adapter.GraphWith(t.Context(), req, with)
	if err != nil {
		t.Fatalf("the create step is not plannable with both facts: %v", err)
	}
	if len(g.Steps) != 1 || g.Steps[0].Params["created_by_intent"] != "int_synth0001" || g.Steps[0].Params["epoch"] != "3" {
		t.Fatalf("the create step's params are %v, want created_by_intent and epoch from the facts", g.Steps)
	}
	without := plangraphs.PlanContext{Runnable: []string{step}, Facts: map[string]string{intake.IntentIDFact: "int_synth0001"}}
	if _, err := adapter.GraphWith(t.Context(), req, without); err == nil {
		t.Error("the create step was planned without the epoch fact")
	}
}
