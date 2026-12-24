package main

// EXE-18 (REQ-TRU-010, REQ-EXE-001; INV-14; A1853, A1884; SYNTHETIC): the composition takes the capabilities that deliver a handoff from the served pack's own declaration, gives them to Trust, to
// the Recorder and to the plan source, and does nothing for a pack that declares none.

import (
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// chsDelivery is a capability no shipped pack has.
func chsDelivery() string { return firstPackID("cap.deliver_handoff_synthetic") }

// chsPack is the shipped pack read in memory with one more capability, bound as the delivery of a declared handoff. The pack file is not touched.
func chsPack(t *testing.T) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	var m map[string]any
	if err := json.Unmarshal(v.Pack, &m); err != nil {
		t.Fatal(err)
	}
	m["schema_version"] = "3.1"
	caps := m["capabilities"].([]any)
	for _, c := range caps {
		if cp := c.(map[string]any); cp["capability_id"] == boundCapability {
			deliver := maps.Clone(cp)
			deliver["capability_id"] = chsDelivery()
			deliver["adapter_binding"] = map[string]any{"connector_ref": "tenant_setting", "command": connector.HandoffCommand, "param_map": map[string]any{"handoff_ref": "handoff_ref"}}
			caps = append(caps, deliver)
		}
	}
	m["capabilities"] = caps
	m["archetype_bindings"] = append(m["archetype_bindings"].([]any), map[string]any{"capability_id": chsDelivery(), "archetype": "DELIVER_HANDOFF"})
	other := firstPackID("cap.record_investigation_evidence")
	m["handoff"] = map[string]any{"steps": []any{map[string]any{"capability_id": chsDelivery()}, map[string]any{"capability_id": other}}, "destinations": []any{"CONSOLE", "CONNECTOR"},
		"destination_has_status": false}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p, err := trustpack.LoadVerified(raw, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrustIsToldTheDeliveryStepOfTheServedPackAndNoOther(t *testing.T) {
	env := Env{Getenv: envMap{EnvTrustDBTimeout: "1000"}.get}
	declared := chsPack(t)
	other := firstPackID("cap.record_investigation_evidence")
	for _, tc := range []struct {
		name   string
		pack   *trustpack.Pack
		logins map[string]*pgxpool.Pool
		env    Env
		want   bool
	}{
		{"a pack that declares a handoff", declared, psPools(t), env, true},
		{"a pack that declares none", decPack(t), psPools(t), env, false},
		{"no Trust login", declared, nil, env, false},
		{"no timeout", declared, psPools(t), Env{Getenv: envMap{}.get}, false},
	} {
		svc := &intake.Service{}
		d := composeDeps{Pack: func(Env) (*trustpack.Pack, error) { return tc.pack, nil }}
		if err := plugHandoffSteps(d, tc.env, Components{TrustLogins: tc.logins}, TrustParts{Service: svc}); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := svc.HandoffSteps != nil && svc.Dispositions != nil && svc.HandoffSteps.Contains(chsDelivery()); got != tc.want {
			t.Errorf("%s: plugged %v, want %v", tc.name, got, tc.want)
		}
		if svc.HandoffSteps != nil && svc.HandoffSteps.Contains(other) {
			t.Errorf("%s: a step that only adds evidence is taken for the delivery", tc.name)
		}
	}
	if err := plugHandoffSteps(composeDeps{}, env, Components{TrustLogins: psPools(t)}, TrustParts{}); err != nil {
		t.Errorf("no Trust service: %v", err)
	}
}

func TestTheRecorderKnowsTheDeliveryAsAStepOfADisposition(t *testing.T) {
	in := decInputs(t, nil)
	in.Pack = chsPack(t)
	cfg, missing, err := decisionRecorderConfig(in)
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing %v, err %v", missing, err)
	}
	before, _, err := decisionRecorderConfig(decInputs(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Escalation.Contains(chsDelivery()) || !cfg.Escalation.Contains(boundCapability) {
		t.Error("a delivery, or a step of today's plan, could be recorded without the ESCALATE it follows")
	}
	if before.Escalation.Contains(chsDelivery()) {
		t.Error("a pack that declares no delivery has one")
	}
}

func TestThePlanSourceOfAPackKnowsItsHandoffAndReadsItsPins(t *testing.T) {
	in := writePathIn{Parts: &executionParts{ExecutionPools: psPools(t)}}
	src, err := planSourceOfPack(in, chsPack(t), 4096, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !src.Handoffs.delivers(chsDelivery()) || src.Handoffs.delivers(firstPackID("cap.record_investigation_evidence")) || absent(src.Handoffs.Pins) {
		t.Errorf("handoffs %+v; want the one delivery and a reader of its pins", src.Handoffs)
	}
	if src, err = planSourceOfPack(in, decPack(t), 4096, time.Second); err != nil || src.Handoffs.delivers(chsDelivery()) {
		t.Errorf("a pack that declares no handoff: %+v, %v", src, err)
	}
}
