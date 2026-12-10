package bridge_test

// PCK-07 A1 (A1071 D5; INV-05, INV-14, REQ-CAP-002): the Dispatcher and the Revalidator work by archetype. A pack with other capability ids, bound to the same four archetypes, is
// dispatched and revalidated with no change to the bridge; an id the pack did not bind has no path. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/ports"
)

type fakeConnector struct {
	supports map[ports.Archetype]bool
	performs []ports.ActionRequest
	revals   []ports.RevalidationRequest
	result   ports.ActionResult
}

func (f *fakeConnector) Supports(a ports.Archetype) bool { return f.supports[a] }
func (f *fakeConnector) Perform(_ context.Context, r ports.ActionRequest) ports.ActionResult {
	f.performs = append(f.performs, r)
	return f.result
}
func (f *fakeConnector) Revalidate(_ context.Context, r ports.RevalidationRequest) (ports.Revalidation, error) {
	f.revals = append(f.revals, r)
	return ports.Revalidation{Passed: true}, nil
}
func (f *fakeConnector) FindByKey(context.Context, string, string) (ports.TargetPage, error) {
	return ports.TargetPage{}, nil
}

func otherPack(t *testing.T) ports.Bindings {
	t.Helper()
	b, err := ports.NewBindings(map[string]ports.Binding{
		"zz.cap.open_item": {Archetype: ports.CreateWorkItem, Class: ports.NoValueTransfer},
		"zz.cap.hand_over": {Archetype: ports.RouteWorkItem, Class: ports.NoValueTransfer},
		"zz.cap.attach":    {Archetype: ports.AppendEvidence, Class: ports.NoValueTransfer},
		"zz.cap.note_ref":  {Archetype: ports.LogReference, Class: ports.NoValueTransfer},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func allSupported() map[ports.Archetype]bool {
	return map[ports.Archetype]bool{ports.CreateWorkItem: true, ports.RouteWorkItem: true, ports.AppendEvidence: true, ports.LogReference: true}
}

// A1071: the pack's ids, whatever they are, reach the connector as the archetype they are bound to, with the request's key, tenant, principal, target, versions and parameters.
func TestAnyPacksIdsReachTheConnectorAsTheirArchetype(t *testing.T) {
	want := map[string]ports.Archetype{"zz.cap.open_item": ports.CreateWorkItem, "zz.cap.hand_over": ports.RouteWorkItem, "zz.cap.attach": ports.AppendEvidence, "zz.cap.note_ref": ports.LogReference}
	for id, arch := range want {
		f := &fakeConnector{supports: allSupported(), result: ports.ActionResult{Class: ports.ClassAck2xx, ExternalAck: "ack_1", RawCode: "201"}}
		d := bridge.Dispatcher{Bindings: otherPack(t), Connector: f}
		req := controller.DispatchRequest{TenantID: "ten_aa", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_abc", CapabilityID: id, TargetRef: "ref_1", TimeoutMS: 1500,
			Params: map[string]any{"k": "v"}, ExpectedFrom: []controller.TargetVersion{{VersionToken: "v7"}}}
		got := d.Dispatch(context.Background(), req)
		if got.Class != controller.TransportAck2xx || got.ExternalAck != "ack_1" || got.RawCode != "201" {
			t.Errorf("%s: result %+v", id, got)
		}
		if len(f.performs) != 1 {
			t.Fatalf("%s: %d connector calls; want exactly 1", id, len(f.performs))
		}
		p := f.performs[0]
		if p.Archetype != arch || p.TenantID != "ten_aa" || p.PrincipalID != "usr_100" || p.IdempotencyKey != "idk_v1_abc" || p.TargetRef != "ref_1" || p.Timeout.Milliseconds() != 1500 ||
			len(p.ExpectedVersionTokens) != 1 || p.ExpectedVersionTokens[0] != "v7" || p.Params["k"] != "v" {
			t.Errorf("%s: request %+v; want archetype %s and the request's fields", id, p, arch)
		}
	}
}

// INV-05, REQ-CAP-002: an id the pack did not bind, an archetype the connector does not implement, and no connector at all are defects and no call.
func TestNoBindingNoSupportOrNoConnectorIsADefectAndNoCall(t *testing.T) {
	cases := map[string]struct {
		d  bridge.Dispatcher
		id string
		f  *fakeConnector
	}{}
	f1 := &fakeConnector{supports: allSupported()}
	cases["an id the pack did not bind"] = struct {
		d  bridge.Dispatcher
		id string
		f  *fakeConnector
	}{bridge.Dispatcher{Bindings: otherPack(t), Connector: f1}, "zz.cap.transfer_out", f1}
	f2 := &fakeConnector{supports: map[ports.Archetype]bool{ports.CreateWorkItem: true}}
	cases["an archetype the connector does not implement"] = struct {
		d  bridge.Dispatcher
		id string
		f  *fakeConnector
	}{bridge.Dispatcher{Bindings: otherPack(t), Connector: f2}, "zz.cap.attach", f2}
	f3 := &fakeConnector{supports: allSupported()}
	cases["the zero bindings"] = struct {
		d  bridge.Dispatcher
		id string
		f  *fakeConnector
	}{bridge.Dispatcher{Connector: f3}, "zz.cap.open_item", f3}
	for name, c := range cases {
		got := c.d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: c.id, TargetRef: "r"})
		if got.Class != controller.TransportDefect || got.RawCode != ports.RawCodeNoAdapter || len(c.f.performs) != 0 {
			t.Errorf("%s: %+v with %d calls; want a NO_ADAPTER_FOR_CAPABILITY defect and none", name, got, len(c.f.performs))
		}
	}
	if got := (bridge.Dispatcher{Bindings: otherPack(t)}).Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "zz.cap.open_item"}); got.Class != controller.TransportDefect {
		t.Errorf("no connector: %+v; want a defect", got)
	}
}

// REQ-EXE-003: the Revalidator asks the connector's reader by archetype, with the grant's tenant, principal, target and versions and the plan step's parameters. An unbound id is an error
// (the grant is void) and no read.
func TestTheRevalidatorAsksTheReaderByArchetypeAndAnUnboundIdIsAnError(t *testing.T) {
	f := &fakeConnector{supports: allSupported()}
	r := bridge.Revalidator{Bindings: otherPack(t), Reader: f}
	g := controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_100", TargetRef: "ref_1", TargetVersions: []controller.TargetVersion{{VersionToken: "v7"}}}
	step := controller.PlanStep{CapabilityID: "zz.cap.hand_over", Params: map[string]any{"k": "v"}}
	if rev, err := r.Revalidate(context.Background(), g, step); err != nil || !rev.Passed {
		t.Fatalf("revalidate = %+v, %v", rev, err)
	}
	if len(f.revals) != 1 || f.revals[0].Archetype != ports.RouteWorkItem || f.revals[0].TenantID != "ten_aa" || f.revals[0].PrincipalID != "usr_100" || f.revals[0].TargetRef != "ref_1" ||
		len(f.revals[0].ExpectedVersionTokens) != 1 || f.revals[0].ExpectedVersionTokens[0] != "v7" || f.revals[0].Params["k"] != "v" {
		t.Errorf("reader asked %+v", f.revals)
	}
	step.CapabilityID = "zz.cap.transfer_out"
	if rev, err := r.Revalidate(context.Background(), g, step); err == nil || rev.Passed || len(f.revals) != 1 {
		t.Errorf("an unbound id: %+v, %v, %d reads; want an error and no read", rev, err, len(f.revals))
	}
}
