package main

// SYNTHETIC. GW1 (A1320, A1330; REQ-EXE-006, REQ-EXE-007, REQ-EXE-004, INV-03, INV-14): the governed capabilities of the real pack go to the connector their descriptor names; every other
// capability keeps the case Site; a governed capability without a binding is refused at build.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type routeConnector struct{ applied, read, effect []string }

func (c *routeConnector) Apply(_ context.Context, r contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	c.applied = append(c.applied, r.Command)
	return contracts.ActionConnectorV1ApplyResponse(`{"result":"REFUSED","reason":"x"}`)
}

func (c *routeConnector) ReadState(_ context.Context, r contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	c.read = append(c.read, string(r.SubjectRef))
	return contracts.ActionConnectorV1ReadStateResponse{VersionToken: "v1"}, nil
}

func (c *routeConnector) EffectRows(_ context.Context, _ contracts.CommonV1TenantId, entity, _, _ string) (string, string, []map[string]any, error) {
	c.effect = append(c.effect, entity)
	return "ABSENT_AUTHORITATIVE", "", nil, nil
}

type restDispatcher struct{ n int }

func (r *restDispatcher) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	r.n++
	return controller.TransportResult{}
}

type restRevalidator struct{ n int }

func (r *restRevalidator) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	r.n++
	return controller.Revalidation{Passed: true}, nil
}

func packDescriptors(t *testing.T) []contracts.CapabilityDescriptorV3 {
	t.Helper()
	return packDescriptorsOf(t, "fintech_v1.json")
}

func packDescriptorsOf(t *testing.T, packFile string) []contracts.CapabilityDescriptorV3 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), packFile))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Capabilities []contracts.CapabilityDescriptorV3 `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Capabilities
}

func TestTheGovernedCapabilitiesGoToTheConnectorAndTheRestStayWithTheCaseSite(t *testing.T) {
	ds := packDescriptors(t)
	var governed []string
	for _, d := range ds {
		if d.GovernedWrite != nil {
			governed = append(governed, string(d.CapabilityId))
		}
	}
	sort.Strings(governed)
	if len(governed) != 3 {
		t.Fatalf("the pack declares %d governed capabilities, want 3", len(governed))
	}
	c, rd, rr := &routeConnector{}, &restDispatcher{}, &restRevalidator{}
	route, effects, err := newGovernedRoute(ds, c, rd, rr)
	if err != nil || route == nil || len(effects) != 3 {
		t.Fatalf("route: %v %v %v", route, effects, err)
	}
	ctx := context.Background()
	for _, id := range governed {
		route.Dispatch(ctx, controller.DispatchRequest{TenantID: "ten_a", CapabilityID: id, TargetRef: "tx_1", SlotKey: "slot", IdempotencyKey: "idem_1", Params: map[string]any{}})
		g := controller.Grant{TenantID: "ten_a", TargetRef: "tx_1", TargetVersions: []controller.TargetVersion{{ResourceRef: "tx_1", VersionToken: "v1"}}}
		if rv, err := route.Revalidate(ctx, g, controller.PlanStep{CapabilityID: id}); err != nil || !rv.Passed {
			t.Fatalf("revalidate %s: %v %v", id, rv, err)
		}
		if effects[id] == nil {
			t.Errorf("%s has no effect reader", id)
		}
	}
	if rd.n != 0 || rr.n != 0 {
		t.Fatalf("a governed capability reached the case Site (%d, %d)", rd.n, rr.n)
	}
	if len(c.read) != 3 {
		t.Errorf("fresh reads = %d, want 3", len(c.read))
	}
	route.Dispatch(ctx, controller.DispatchRequest{CapabilityID: "some.other.capability", TargetRef: "x"})
	if _, err := route.Revalidate(ctx, controller.Grant{}, controller.PlanStep{CapabilityID: "some.other.capability"}); err != nil || rd.n != 1 || rr.n != 1 {
		t.Fatalf("an ungoverned capability must stay with the case Site: %v %d %d", err, rd.n, rr.n)
	}
}

func TestAGovernedCapabilityWithNoBindingIsRefusedAtBuild(t *testing.T) {
	ds := packDescriptors(t)
	for i := range ds {
		if ds[i].GovernedWrite != nil {
			ds[i].AdapterBinding = nil
			break
		}
	}
	if _, _, err := newGovernedRoute(ds, &routeConnector{}, nil, nil); err == nil {
		t.Fatal("a governed capability with no adapter binding built")
	}
}

func TestWithNoGovernedCapabilityThereIsNoRoute(t *testing.T) {
	var none []contracts.CapabilityDescriptorV3
	if r, e, err := newGovernedRoute(none, &routeConnector{}, nil, nil); r != nil || e != nil || err != nil {
		t.Fatalf("%v %v %v", r, e, err)
	}
}

func TestWithNoRestSeamAnUngovernedCapabilityIsNotSent(t *testing.T) {
	c := &routeConnector{}
	route, _, _ := newGovernedRoute(packDescriptors(t), c, nil, nil)
	got := route.Dispatch(context.Background(), controller.DispatchRequest{TenantID: "ten_a", CapabilityID: "some.other.capability", TargetRef: "tx", SlotKey: "s", IdempotencyKey: "i"})
	if len(c.applied) != 0 || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
		t.Fatalf("sent or wrong class: %v %+v", c.applied, got)
	}
	if _, err := route.Revalidate(context.Background(), controller.Grant{}, controller.PlanStep{CapabilityID: "some.other.capability"}); err == nil {
		t.Fatal("revalidated an ungoverned capability with no case Site")
	}
}

func TestTheGovernedSeamsAreUntouchedWithoutSettingsAndNameWhatIsMissing(t *testing.T) {
	rd := &restDispatcher{}
	seams := writePathSeams{Dispatcher: rd}
	got, effects, gaps, err := completeGovernedSeams(Env{Getenv: func(string) string { return "" }}, nil, seams)
	if err != nil || effects != nil || gaps != nil || got.Dispatcher != controller.Dispatcher(rd) {
		t.Fatalf("no setting changed something: %v %v %v", effects, gaps, err)
	}
	some := map[string]string{"NOEMA_GOVERNED_TENANT_ID": "ten_a"}
	_, _, gaps, err = completeGovernedSeams(Env{Getenv: func(n string) string { return some[n] }}, nil, seams)
	if err != nil || len(gaps) != 2 || gaps[0] != "execution: NOEMA_GOVERNED_BINDING_FILE missing" || gaps[1] != "execution: NOEMA_GOVERNED_TARGETS_FILE missing" {
		t.Fatalf("gaps: %v %v", gaps, err)
	}
}
