package controller_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// EXE-11 (N4; INV-03, INV-17; A1534; SYNTHETIC): the params-object checks in action_bound_dispatch_test.go leave one gap if they stand alone: the body that leaves the system is the
// connector's mapped form of those params (binding.Table.Resolve), not the params object itself. These tests close it. The mapped body is read from the last hop the controller calls
// (the Dispatcher), after the in-flight change a hostile holder of the params map makes; the params-object assertion is kept in every case.

// mappedOut resolves every request it is handed through the pack's binding, as the generic connector port does, records the body that would leave, and delegates.
type mappedOut struct {
	inner  controller.Dispatcher
	table  *binding.Table
	bodies []binding.Operation
	before func()
}

func (m *mappedOut) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if m.before != nil {
		m.before()
	}
	op, err := m.table.Resolve(req.CapabilityID, req.Params)
	if err != nil {
		return controller.TransportResult{Class: controller.TransportDefect, RawCode: "UNMAPPED"}
	}
	m.bodies = append(m.bodies, op)
	return m.inner.Dispatch(ctx, req)
}

func syntheticTable(t *testing.T) *binding.Table {
	t.Helper()
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: Capability, ConnectorRef: "sim-conn", Operation: "sim.cmd.create_case",
		ParamMap: map[string]string{"subject": "case_subject", "reason": "case_reason", "queue": "case_queue"}}})
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// wantBody is the mapped form of the params the grant is bound to, renamed by hand from the plan's params and not by Resolve, so the assertion is not the code under test.
func wantBody() map[string]any {
	p := PlanParams()
	return map[string]any{"case_subject": p["subject"], "case_reason": p["reason"], "case_queue": p["queue"]}
}

func TestTheMappedBodyThatLeavesIsTheMappedFormOfTheParamsTheGrantIsBoundTo(t *testing.T) {
	w, c, g := setup(t)
	out := &mappedOut{inner: w, table: syntheticTable(t)}
	hash := &hashingOut{inner: out}
	c.Out = hash
	if res, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || res.Receipt == nil {
		t.Fatalf("%+v %v", res, err)
	}
	if len(hash.hashes) != 1 || hash.hashes[0] != g.Grant.ParamsHash {
		t.Fatalf("the params object that left must hash to %s, got %v", g.Grant.ParamsHash, hash.hashes)
	}
	if len(out.bodies) != 1 || out.bodies[0].Name != "sim.cmd.create_case" || !reflect.DeepEqual(out.bodies[0].Params, wantBody()) {
		t.Fatalf("the mapped body that left is %+v, want %v", out.bodies, wantBody())
	}
}

func TestAnInFlightChangeNeverReachesTheMappedBody(t *testing.T) {
	w, c, g := setup(t)
	rev := &mutatingReval{inner: w}
	out := &mappedOut{inner: w, table: syntheticTable(t)}
	out.before = func() { rev.held["queue"] = "CHANGED_WHILE_IN_FLIGHT"; rev.held["extra"] = "x" } // just before the write leaves
	hash := &hashingOut{inner: out}
	c.Reval, c.Out = rev, hash
	if res, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || res.Receipt == nil {
		t.Fatalf("a clean run still dispatches: %+v %v", res, err)
	}
	if len(hash.hashes) != 1 || hash.hashes[0] != g.Grant.ParamsHash {
		t.Fatalf("params object: got %v, want %s", hash.hashes, g.Grant.ParamsHash)
	}
	if len(out.bodies) != 1 || !reflect.DeepEqual(out.bodies[0].Params, wantBody()) {
		t.Fatalf("the mapped body that left carries the in-flight change: %+v, want %v", out.bodies, wantBody())
	}
}

func TestAChangeAfterTheGrantCheckLeavesNoMappedBodyAtAll(t *testing.T) {
	w, c, g := setup(t)
	out := &mappedOut{inner: w, table: syntheticTable(t)}
	c.Reval = &mutatingReval{inner: w, set: map[string]any{"queue": "ATTACKER_QUEUE"}}
	c.Out = out
	res, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || res.Void != controller.VoidBindingMismatch || res.Receipt != nil {
		t.Fatalf("%+v %v", res, err)
	}
	if len(out.bodies) != 0 || len(w.Snapshot().Dispatches) != 0 {
		t.Fatalf("no body may leave: bodies %+v, dispatches %+v", out.bodies, w.Snapshot().Dispatches)
	}
}
