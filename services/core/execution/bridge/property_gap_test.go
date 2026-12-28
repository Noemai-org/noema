package bridge_test

// TST-01 gap 3 (INV-05, INV-18, REQ-CAP-002; INV-08, REQ-EXE-002). Everything here is SYNTHETIC.
//
// INV-05, at the dispatcher: of every capability ID the fintech pack registers, prohibited or not, and of any ID made up, only the governed writes the pack binds may reach the connector. Every other
// ID gets NO_ADAPTER_FOR_CAPABILITY and makes no call.
// INV-08, at the dispatcher: the key the connector sees is the key of the request, whatever the attempt number.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const fintechPack = "../../../../packs/fintech_v1.json"

type failer interface {
	Fatalf(format string, args ...any)
}

// shipped is the pack's registry and the bindings of its governed writes, as the composition builds them.
func shipped(t testing.TB) (*registry.Registry, map[string]binding.Descriptor, *binding.Table) {
	t.Helper()
	raw, err := os.ReadFile(fintechPack)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Load(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("the fintech pack did not load: %v", err)
	}
	var pack struct {
		Capabilities []contracts.CapabilityDescriptorV3 `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	mapped := map[string]binding.Descriptor{}
	var bound []binding.Descriptor
	for i := range pack.Capabilities {
		if pack.Capabilities[i].GovernedWrite == nil {
			if pack.Capabilities[i].AdapterBinding != nil {
				t.Errorf("%s has an adapter binding and is not governed: every write of the pack is a governed one (A2309)", pack.Capabilities[i].CapabilityId)
			}
			continue
		}
		d, err := binding.FromDescriptor(&pack.Capabilities[i])
		if err != nil {
			t.Fatal(err)
		}
		mapped[d.CapabilityID] = d
		bound = append(bound, d)
	}
	table, err := binding.New(bound)
	if err != nil || len(mapped) == 0 {
		t.Fatalf("%d governed bindings, %v", len(mapped), err)
	}
	return reg, mapped, table
}

// checkNoPath: whatever governed write a request is shaped as, one that names id reaches no connector.
func checkNoPath(t failer, table *binding.Table, mapped map[string]binding.Descriptor, id string) {
	for _, d := range mapped {
		a, req := &applier{answer: `{}`}, request()
		req.CapabilityID, req.Params = id, map[string]any{}
		for name := range d.ParamMap {
			req.Params[name] = "1"
		}
		got := bridge.ConnectorDispatcher{Table: table, Connector: a}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" || len(a.got) != 0 {
			t.Fatalf("%q: %+v with %d connector calls; want NO_ADAPTER_FOR_CAPABILITY and none", id, got, len(a.got))
		}
	}
}

func TestINV05OnlyTheGovernedWritesReachTheConnectorAndEveryRegisteredIDIsChecked(t *testing.T) {
	r, mapped, table := shipped(t)
	if len(r.Prohibited()) == 0 {
		t.Fatal("no prohibited IDs to test")
	}
	for id := range mapped {
		if !r.Registered(id) || r.IsProhibited(id) {
			t.Fatalf("%s is bound to a connector but the pack does not register it as allowed", id)
		}
	}
	checked := 0
	for _, id := range r.IDs() {
		if _, ok := mapped[id]; ok {
			continue
		}
		checkNoPath(t, table, mapped, id)
		checked++
	}
	if want := len(r.IDs()) - len(mapped); checked != want {
		t.Fatalf("checked %d IDs, want %d", checked, want)
	}
}

func TestINV05NoIDOutsideTheGovernedSetReachesTheConnector(t *testing.T) {
	r, mapped, table := shipped(t)
	rapid.Check(t, func(rt *rapid.T) {
		id := rapid.OneOf(rapid.SampledFrom(r.Prohibited()), rapid.SampledFrom(r.IDs()), rapid.StringN(0, 60, 80)).Draw(rt, "id")
		switch rapid.IntRange(0, 3).Draw(rt, "disguise") {
		case 1:
			id = strings.ToUpper(id)
		case 2:
			id = " " + id + "\n"
		case 3:
			id = "../" + id
		}
		if _, ok := mapped[id]; ok {
			rt.Skip()
		}
		checkNoPath(rt, table, mapped, id)
	})
}

// INV-08, REQ-EXE-002: a retry increments the attempt and keeps the key; the connector sees the request's key and nothing derived from the attempt.
func TestINV08TheConnectorSeesTheRequestsKeyForEveryAttempt(t *testing.T) {
	table := governedTable(t)
	rapid.Check(t, func(rt *rapid.T) {
		a, req := &applier{answer: `{}`}, request()
		req.IdempotencyKey = "idk_v1_" + rapid.StringMatching(`[a-f0-9]{8,64}`).Draw(rt, "key")
		req.Attempt = rapid.Int64Range(1, 9).Draw(rt, "attempt")
		bridge.ConnectorDispatcher{Table: table, Connector: a}.Dispatch(context.Background(), req)
		if len(a.got) != 1 || string(a.got[0].IdempotencyKey) != req.IdempotencyKey {
			rt.Fatalf("the connector saw %+v for attempt %d, want the key %q once", a.got, req.Attempt, req.IdempotencyKey)
		}
	})
}
