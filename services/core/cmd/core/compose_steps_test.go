package main

// EXE-16 (A1893, A2048, A2309; REQ-EXE-003, REQ-EXE-011, REQ-CAP-002, REQ-TRU-010; INV-03, INV-07, INV-14, INV-19): what the composition takes from the bindings of a served pack. A write that the
// pack does not bind to a connector is refused, and nothing is sent. The packs are the shipped one, the frozen SYNTHETIC pack with work items, and variants of them.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func capabilityIn(t *testing.T, doc map[string]any, id string) map[string]any {
	t.Helper()
	for _, c := range doc["capabilities"].([]any) {
		if c := c.(map[string]any); c["capability_id"] == id {
			return c
		}
	}
	t.Fatalf("the pack has no %s", id)
	return nil
}

func packField(t *testing.T, raw []byte, field string) json.RawMessage {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc[field]
}

// withArchetypes replaces the archetype bindings of the pack with work items.
func withArchetypes(t *testing.T, change func([]any) []any) []byte {
	return ckEdit(t, workItemsPackBytes(t), func(doc map[string]any) { doc["archetype_bindings"] = change(doc["archetype_bindings"].([]any)) })
}

func withoutArchetype(t *testing.T, kind packdoc.Archetype) []byte {
	return withArchetypes(t, func(b []any) []any {
		return slices.DeleteFunc(b, func(e any) bool { return e.(map[string]any)["archetype"] == string(kind) })
	})
}

// swapped gives the capability of each of the two archetypes to the other: the ids are the same, the pack's word about them is not.
func swapped(t *testing.T, a, b packdoc.Archetype) []byte {
	return withArchetypes(t, func(all []any) []any {
		for _, e := range all {
			switch e := e.(map[string]any); e["archetype"] {
			case string(a):
				e["archetype"] = string(b)
			case string(b):
				e["archetype"] = string(a)
			}
		}
		return all
	})
}

// REQ-CAP-002, INV-03: a write capability of a served pack with no connector binding is refused twice before any request: the plan step says that no adapter exists (E5) and the binding check
// refuses the dispatch (E9). The governed route holds no path of its own for it either, and E7 passes nothing.
func TestACapabilityThePackDoesNotBindIsRefusedByTheComposedCoreAndNothingIsSent(t *testing.T) {
	t.Parallel()
	conn := &routeConnector{}
	for name, tc := range map[string]struct {
		pack       []byte
		capability string
		graphs     map[string][]byte
	}{
		"a write of the pack with work items that never had a binding": {workItemsPackBytes(t), tstComplaint, workItemsVerified(t).ActionGraphs},
		"a write whose binding was removed":                            {ckEdit(t, workItemsPackBytes(t), func(doc map[string]any) { delete(capabilityIn(t, doc, tstRoute), "adapter_binding") }), tstRoute, workItemsVerified(t).ActionGraphs},
	} {
		var ds []contracts.CapabilityDescriptorV3
		if err := json.Unmarshal(packField(t, tc.pack, "capabilities"), &ds); err != nil {
			t.Fatal(err)
		}
		facts, err := stepFactsFromDescriptors(ds)
		if err != nil {
			t.Fatal(err)
		}
		if f, err := facts.StepFacts(context.Background(), tc.capability); err != nil || f.AdapterExists {
			t.Errorf("%s: adapter exists %v, %v; want none", name, f.AdapterExists, err)
		}
		if f, err := facts.StepFacts(context.Background(), tstCreate); err != nil || !f.AdapterExists {
			t.Errorf("%s: the bound write: adapter exists %v, %v; want one", name, f.AdapterExists, err)
		}
		p, err := trustpack.LoadVerified(tc.pack, tc.graphs)
		if err != nil {
			t.Fatal(err)
		}
		route, _, err := newGovernedRoute(packDescriptors(t), conn)
		if err != nil {
			t.Fatal(err)
		}
		checked, err := writePathDispatcherOf(route, []*trustpack.Pack{p})
		if err != nil {
			t.Fatal(err)
		}
		req := controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_1", TargetRef: "syn.transaction:TX1", IdempotencyKey: "idk_v1_a", Attempt: 1, CapabilityID: tc.capability, TimeoutMS: 1000,
			Params: map[string]any{"case_id": "case_1"}, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "syn.transaction:TX1", Source: "syn", VersionToken: "v1"}}}
		for side, d := range map[string]controller.Dispatcher{"the binding check": checked, "the governed route alone": route} {
			if got := d.Dispatch(context.Background(), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
				t.Errorf("%s, %s: %+v; want a defect NO_ADAPTER_FOR_CAPABILITY", name, side, got)
			}
		}
		if got, err := route.Revalidate(context.Background(), controller.Grant{TenantID: "ten_aa", TargetRef: "syn.transaction:TX1"}, controller.PlanStep{CapabilityID: tc.capability}); err == nil || got.Passed {
			t.Errorf("%s: revalidated %+v, %v; want an error", name, got, err)
		}
	}
	if len(conn.applied)+len(conn.read) != 0 {
		t.Errorf("%d writes and %d reads reached the connector, want none", len(conn.applied), len(conn.read))
	}
}

func TestTheDeliverersAreTheWorkItemCreatesOfEveryServedPack(t *testing.T) { // A1893, A2048, A2309
	raw := workItemsPackBytes(t)
	for name, tc := range map[string]struct {
		packs [][]byte
		want  []string
	}{
		"the shipped pack, which has no work item": {[][]byte{wpPackBytes(t)}, nil},
		"a pack with work items":                   {[][]byte{raw}, []string{tstCreate}},
		"twice the same":                           {[][]byte{raw, raw}, []string{tstCreate}},
		"another capability by its word":           {[][]byte{swapped(t, packdoc.CreateWorkItem, packdoc.RouteWorkItem)}, []string{tstRoute}},
		"a pack that binds no create":              {[][]byte{withoutArchetype(t, packdoc.CreateWorkItem)}, nil},
		"no pack":                                  {nil, nil},
	} {
		if got, err := deliverersOf(tc.packs); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, %v; want %v", name, got, err, tc.want)
		}
	}
	for name, other := range map[string][]byte{"another archetype": swapped(t, packdoc.CreateWorkItem, packdoc.RouteWorkItem), "no archetype": withoutArchetype(t, packdoc.CreateWorkItem)} {
		for _, packs := range [][][]byte{{raw, other}, {other, raw}} { // INV-19, in either order
			if got, err := deliverersOf(packs); !errors.Is(err, errArchetypeConflict) || got != nil {
				t.Errorf("%s: %v, %v; want errArchetypeConflict", name, got, err)
			}
		}
	}
	env := Env{Getenv: func(string) string { return "" }}
	if got, err := deliverersOfServed(env, nil, map[string]packset.Set{"ten_aa": realSet(t)})(); err != nil || len(got) != 0 {
		t.Errorf("the served set: %v, %v; want none, its pack hands nothing over by a step", got, err)
	}
	if got, err := deliverersOfServed(env, workItemsSource(t), nil)(); err != nil || !slices.Equal(got, []string{tstCreate}) {
		t.Errorf("a served pack with work items: %v, %v", got, err)
	}
}

func TestTheFollowUpOfAVerificationIsTheCapabilityThePackBindsToTheRoute(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pack  []byte
		route string
	}{"a pack with work items": {workItemsPackBytes(t), tstRoute}, "another capability by its word": {swapped(t, packdoc.RouteWorkItem, packdoc.AppendEvidence), tstEvidence}, "none": {withoutArchetype(t, packdoc.RouteWorkItem), ""}} {
		o, err := newPackOutcomes(tc.pack)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{tstCreate, tstRoute, tstEvidence, tstComplaint} {
			if got, err := o.For(context.Background(), "ten_aa", id); err != nil || got.Capability.FollowUp != (id == tc.route) {
				t.Errorf("%s: %s is a follow-up %v, %v", name, id, got.Capability.FollowUp, err)
			}
		}
	}
	if _, err := newPackOutcomes(withArchetypes(t, func(b []any) []any { return append(b, b[0]) })); err == nil {
		t.Error("a pack that binds an archetype twice was accepted")
	}
	shipped, err := newPackOutcomes(wpPackBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range governedCapabilities(t) { // the shipped pack has no route: none of its writes is a follow-up
		if got, err := shipped.For(context.Background(), "ten_aa", id); err != nil || got.Capability.FollowUp {
			t.Errorf("%s is a follow-up %v, %v", id, got.Capability.FollowUp, err)
		}
	}
}
