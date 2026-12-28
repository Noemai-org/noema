package bridge_test

// EXE-16 (REQ-EXE-011, REQ-CAP-002; INV-03, INV-14; A1047): the pack's descriptor decides whether a capability is dispatched at all. A capability the binding table has no descriptor for,
// and a parameter the descriptor's param_map does not name, make no call, whatever the dispatcher below could do with them. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type nextDispatcher struct {
	calls []controller.DispatchRequest
}

func (n *nextDispatcher) Dispatch(_ context.Context, r controller.DispatchRequest) controller.TransportResult {
	n.calls = append(n.calls, r)
	return controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "ACK-1"}
}

func boundTable(t *testing.T) *binding.Table {
	t.Helper()
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: "syn.cap.write", ConnectorRef: "con_synth", Operation: "write", ParamMap: map[string]string{"a": "x", "b": "y"}}})
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestABoundCapabilityIsDispatchedOnceAsItWas(t *testing.T) {
	n := &nextDispatcher{}
	req := controller.DispatchRequest{CapabilityID: "syn.cap.write", Params: map[string]any{"a": "1", "b": int64(2)}, IdempotencyKey: "idk_v1_x"}
	got := bridge.BoundDispatcher{Table: boundTable(t), Next: n}.Dispatch(context.Background(), req)
	if got.Class != controller.TransportAck2xx || got.ExternalAck != "ACK-1" || len(n.calls) != 1 || n.calls[0].IdempotencyKey != "idk_v1_x" || len(n.calls[0].Params) != 2 {
		t.Fatalf("result %+v, calls %+v; want the one call passed through unchanged", got, n.calls)
	}
}

func TestAnUnboundCapabilityAParamOutsideTheMapAndAnAbsentPartMakeNoCall(t *testing.T) {
	cases := map[string]struct {
		d    func(n *nextDispatcher) bridge.BoundDispatcher
		req  controller.DispatchRequest
		want string
	}{
		"a capability with no descriptor": {func(n *nextDispatcher) bridge.BoundDispatcher {
			return bridge.BoundDispatcher{Table: boundTable(t), Next: n}
		}, controller.DispatchRequest{CapabilityID: "syn.cap.other"}, "NO_ADAPTER_FOR_CAPABILITY"},
		"a param the map does not name": {func(n *nextDispatcher) bridge.BoundDispatcher {
			return bridge.BoundDispatcher{Table: boundTable(t), Next: n}
		}, controller.DispatchRequest{CapabilityID: "syn.cap.write", Params: map[string]any{"a": "1", "z": "2"}}, "UNKNOWN_PARAMETER"},
		"no table": {func(n *nextDispatcher) bridge.BoundDispatcher { return bridge.BoundDispatcher{Next: n} },
			controller.DispatchRequest{CapabilityID: "syn.cap.write"}, "NO_ADAPTER_FOR_CAPABILITY"},
		"no dispatcher below": {func(*nextDispatcher) bridge.BoundDispatcher { return bridge.BoundDispatcher{Table: boundTable(t)} },
			controller.DispatchRequest{CapabilityID: "syn.cap.write"}, "NO_ADAPTER_FOR_CAPABILITY"},
	}
	for name, c := range cases {
		n := &nextDispatcher{}
		got := c.d(n).Dispatch(context.Background(), c.req)
		if got.Class != controller.TransportDefect || got.RawCode != c.want || len(n.calls) != 0 {
			t.Errorf("%s: result %+v, calls %d; want a defect %q and no call", name, got, len(n.calls), c.want)
		}
	}
}

// A1373 D6 (INV-03, INV-17, REQ-EXE-011): a descriptor whose param_map names `value_hash` binds the write to the hash of the value that was approved. A request without it makes no call, whatever the
// connector below could do with the value. SYNTHETIC.
func TestAWriteWhoseDescriptorBindsAValueHashIsNotSentWithoutIt(t *testing.T) {
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: "syn.cap.bound", ConnectorRef: "con_synth", Operation: "write", ParamMap: map[string]string{"v": "v", "value_hash": "value_hash"}}})
	if err != nil {
		t.Fatal(err)
	}
	for name, params := range map[string]map[string]any{
		"absent":     {"v": "x"},
		"empty":      {"v": "x", "value_hash": ""},
		"not text":   {"v": "x", "value_hash": int64(7)},
		"whitespace": {"v": "x", "value_hash": "  "},
		"nil":        {"v": "x", "value_hash": nil},
		"not a hash": {"v": "x", "value_hash": "abc"},
		"upper-case": {"v": "x", "value_hash": "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789"},
		"too short":  {"v": "x", "value_hash": "sha256:00"},
	} {
		n := &nextDispatcher{}
		got := bridge.BoundDispatcher{Table: tb, Next: n}.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "syn.cap.bound", Params: params, IdempotencyKey: "idk_v1_x"})
		if len(n.calls) != 0 || got.Class == controller.TransportAck2xx {
			t.Errorf("%s: a write without a valid value hash was sent: %+v", name, got)
		}
	}
	n := &nextDispatcher{}
	ok := map[string]any{"v": "x", "value_hash": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	if got := (bridge.BoundDispatcher{Table: tb, Next: n}).Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "syn.cap.bound", Params: ok, IdempotencyKey: "idk_v1_x"}); got.Class != controller.TransportAck2xx || len(n.calls) != 1 {
		t.Fatalf("a write with a valid hash was not sent: %+v", got)
	}
	m := &nextDispatcher{}
	if got := (bridge.BoundDispatcher{Table: boundTable(t), Next: m}).Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "syn.cap.write", Params: map[string]any{"a": "1"}}); got.Class != controller.TransportAck2xx {
		t.Fatalf("a descriptor that names no value hash must not need one: %+v", got)
	}
}
