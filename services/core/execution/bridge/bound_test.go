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
