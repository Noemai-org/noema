package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

type stubBinder struct {
	controller.Binder
	step controller.PlanStep
}

func (s stubBinder) Plan(context.Context, controller.Grant) (controller.PlanStep, error) {
	return s.step, nil
}

// A1405 (diagnostics, log only): which clause of the grant's binding to its stored plan step does not hold is named, by clause name and flag, with no value, hash or identifier.
func TestABindingThatDoesNotHoldNamesTheClauseAndNeverAValue(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(slog.NewJSONHandler(&buf, nil))
	h, err := crypto.HashOf(map[string]any{"k": "v"})
	if err != nil {
		t.Fatal(err)
	}
	g := controller.Grant{PlanHash: "plh_secret", PlanStep: 1, CapabilityID: "cap_x", ParamsHash: h, SchemaVersion: "2.0.0", SlotKey: "slot_secret", SlotEpoch: 1}
	good := controller.PlanStep{PlanHash: "plh_secret", Step: 1, CapabilityID: "cap_x", Registered: true, AdapterExists: true, Params: map[string]any{"k": "v"}, GovernedWrite: true,
		ConnectorRef: "c", ConnectorCommand: "m", MinConnectorTier: "B"}
	if _, err := (reportingBinder{Binder: stubBinder{step: good}, log: l}).Plan(context.Background(), g); err != nil || buf.Len() != 0 {
		t.Fatalf("a binding that holds logs nothing: %v %s", err, buf.String())
	}
	bad := good
	bad.Params = map[string]any{"k": "other"}
	bad.ConnectorRef = ""
	if _, err := (reportingBinder{Binder: stubBinder{step: bad}, log: l}).Plan(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{`"params_hash_equal":false`, `"plan_hash_equal":true`, `"connector_ref_set":false`, "plan binding"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %s in %s", want, out)
		}
	}
	for _, secret := range []string{"plh_secret", "slot_secret", "other", h} {
		if strings.Contains(out, secret) {
			t.Fatalf("a value reached the log: %s", out)
		}
	}
}
