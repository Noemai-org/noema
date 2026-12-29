package main

// PCK-07 (REQ-CAP-002, REQ-CAP-007; INV-05, INV-14; BD-08; A1073, A2384): the integration contract's capability classes gate the write route. A capability the contract does not make callable is never
// dispatched; a deployment that names an integration contract it cannot load, or that lists a governed capability the contract does not make callable, does not start. The documents are the
// contract fixtures (SYNTHETIC); no test names a pack's capability id (INV-14).

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

const gateFixtureDir = "../../../../contracts/fixtures/valid/integration-contract.v3"

func gateFixture(t *testing.T, name string) ([]byte, map[string][]string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(gateFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Classes []struct {
			ID          string `json:"capability_id"`
			Consequence string `json:"consequence_class"`
		} `json:"capability_classes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	by := map[string][]string{}
	for _, c := range doc.Classes {
		by[c.Consequence] = append(by[c.Consequence], c.ID)
	}
	return raw, by
}

type recordingDispatcher struct{ got []string }

func (r *recordingDispatcher) Dispatch(_ context.Context, req controller.DispatchRequest) controller.TransportResult {
	r.got = append(r.got, req.CapabilityID)
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: "INNER"}
}

func TestTheIntegrationGateRefusesWhatTheContractDoesNotMakeCallable(t *testing.T) {
	raw, by := gateFixture(t, "synthetic_fintech_governed_writes.json")
	gate, err := newIntegrationGate(raw)
	if err != nil {
		t.Fatal(err)
	}
	inner := &recordingDispatcher{}
	d := gate.guard(inner)
	for _, id := range by["ORIGINATES_VALUE_TRANSFER"] {
		res := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: id})
		if res.RawCode != "CAPABILITY_NOT_CALLABLE" || res.Class != controller.TransportDefect {
			t.Errorf("%s originates a value transfer: got %+v, want a defect CAPABILITY_NOT_CALLABLE", id, res)
		}
	}
	res := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "zzz.cap.never_listed"})
	if res.RawCode != "CAPABILITY_NOT_CALLABLE" {
		t.Errorf("a capability with no class: got %+v, want CAPABILITY_NOT_CALLABLE", res)
	}
	if len(inner.got) != 0 {
		t.Fatalf("the inner dispatcher was called for %v; a refused capability sends nothing", inner.got)
	}
	if len(by["TRANSFERS_VALUE"]) == 0 {
		t.Fatal("the fixture has no TRANSFERS_VALUE capability")
	}
	id := by["TRANSFERS_VALUE"][0]
	if res := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: id}); res.RawCode != "INNER" || len(inner.got) != 1 {
		t.Errorf("a callable capability must reach the inner dispatcher: got %+v, calls %v", res, inner.got)
	}
}

func TestTheIntegrationGateRefusesAGovernedCapabilityTheContractDoesNotMakeCallable(t *testing.T) {
	raw, by := gateFixture(t, "synthetic_fintech_governed_writes.json")
	gate, err := newIntegrationGate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.requireCallable(map[string]bool{by["TRANSFERS_VALUE"][0]: true}); err != nil {
		t.Errorf("a callable governed capability was refused: %v", err)
	}
	for _, id := range append([]string{"zzz.cap.never_listed"}, by["ORIGINATES_VALUE_TRANSFER"]...) {
		err := gate.requireCallable(map[string]bool{id: true})
		if !errors.Is(err, errNotCallable) {
			t.Errorf("%s: got %v, want errNotCallable", id, err)
		}
	}
}

func TestAnIntegrationContractThatCannotBeLoadedRefusesStart(t *testing.T) {
	env := Env{
		Getenv:   func(n string) string { return map[string]string{EnvIntegrationContract: "/x/contract.json"}[n] },
		ReadFile: func(string) ([]byte, error) { return []byte(`{"not":"a contract"}`), nil },
	}
	g, err := integrationGateFrom(env)
	if err == nil || g != nil || !strings.Contains(err.Error(), EnvIntegrationContract) {
		t.Fatalf("got %v, %v; want a refusal that names %s", g, err, EnvIntegrationContract)
	}
	if strings.Contains(err.Error(), "/x/contract.json") {
		t.Error("the refusal carries the path")
	}
	env.Getenv = func(string) string { return "" }
	if g, err := integrationGateFrom(env); g != nil || err != nil {
		t.Fatalf("with no setting the gate is absent and not an error; got %v, %v", g, err)
	}
}
