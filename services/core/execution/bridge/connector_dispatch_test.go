package bridge_test

// SYNTHETIC. GW1 (A1320, A1332; REQ-EXE-006, REQ-EXE-007, REQ-EXE-011; INV-03, INV-07, INV-12): the dispatcher of a governed write sends one apply through the connector port, under the descriptor's
// command and parameter names, with the grant's slot and expected version, and reads every answer as the transport class it is. A timeout, a reset, a 5xx or silence is never a refusal.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type applier struct {
	got    []contracts.ActionConnectorV1ApplyRequest
	answer string
}

func (a *applier) Apply(_ context.Context, r contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	a.got = append(a.got, r)
	return contracts.ActionConnectorV1ApplyResponse(a.answer)
}

func governedTable(t *testing.T) *binding.Table {
	t.Helper()
	tb, err := binding.New([]binding.Descriptor{{CapabilityID: "x.cap.make", ConnectorRef: "x.conn", Operation: "x.cmd.make", ParamMap: map[string]string{"thing": "ref", "size": "size"}}})
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func request() controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: "ten_synthetic01", PrincipalID: "usr_synth009", IdempotencyKey: "idk_v1_ab12", CapabilityID: "x.cap.make", TargetRef: "x.thing:T1", SlotKey: "slot_synth_1",
		Params: map[string]any{"thing": "T1", "size": 25}, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "x.thing:T1", Source: "t", VersionToken: "v7"}}, TimeoutMS: 1000}
}

func TestTheConnectorDispatcherSendsOneApplyUnderTheDescriptorsNames(t *testing.T) {
	a := &applier{answer: `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"x.cmd.make","effect_ref":"eff_1","applied_at":"2026-12-15T10:00:00Z"}}`}
	got := bridge.ConnectorDispatcher{Table: governedTable(t), Connector: a}.Dispatch(context.Background(), request())
	if got.Class != controller.TransportAck2xx || got.ExternalAck != "eff_1" {
		t.Fatalf("got %+v", got)
	}
	if len(a.got) != 1 {
		t.Fatalf("%d applies", len(a.got))
	}
	r := a.got[0]
	if r.Command != "x.cmd.make" || string(r.SubjectRef) != "x.thing:T1" || string(r.IdempotencyKey) != "idk_v1_ab12" || r.SlotKey != "slot_synth_1" || r.ExpectedVersion != "v7" || string(r.TenantId) != "ten_synthetic01" {
		t.Errorf("request %+v", r)
	}
	var size int
	if _, ok := r.Params["size"]; !ok || json.Unmarshal(r.Params["size"], &size) != nil || size != 25 || len(r.Params) != 2 {
		t.Errorf("params %v", r.Params)
	}
}

func TestEveryAnswerOfTheConnectorIsItsOwnTransportClass(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		class  controller.TransportClass
		raw    string
	}{
		"duplicate": {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"DUPLICATE","existing":{"command":"x.cmd.make","effect_ref":"eff_0","applied_at":"2026-12-15T10:00:00Z"}}`, controller.TransportDuplicate409, ""},
		"version":   {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"VERSION_CONFLICT","current_version":"v8"}`, controller.TransportVersionConflict, ""},
		"refused":   {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"VALUE_UNVERIFIED"}`, controller.TransportRejected4xx, "VALUE_UNVERIFIED"},
		"timeout":   {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"TIMEOUT"}`, controller.TransportTimeout, ""},
		"reset":     {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"CONNECTION_RESET"}`, controller.TransportConnectionReset, ""},
		"server":    {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"SERVER_ERROR"}`, controller.TransportServer5xx, ""},
		"silence":   {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"SILENCE"}`, controller.TransportNoResponse, ""},
		"garbage":   {`not json`, controller.TransportNoResponse, ""},
		"unlisted":  {`{"schema_version":"1.0","operation":"apply","kind":"response","result":"MAYBE"}`, controller.TransportNoResponse, ""},
	} {
		got := bridge.ConnectorDispatcher{Table: governedTable(t), Connector: &applier{answer: tc.answer}}.Dispatch(context.Background(), request())
		if got.Class != tc.class || got.RawCode != tc.raw {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// EC-E06 (REQ-EXE-002; INV-08): the target refused the same key with another payload. It is a refusal, and the controller must hear that it was a collision, because that is a security event.
func TestATargetThatRefusesTheKeyWithAnotherPayloadIsReportedAsACollision(t *testing.T) {
	for code, want := range map[string]bool{"IDEMPOTENCY_CONFLICT": true, "SUBJECT_HELD": false, "idempotency_conflict": false} {
		a := &applier{answer: `{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"` + code + `"}`}
		got := bridge.ConnectorDispatcher{Table: governedTable(t), Connector: a}.Dispatch(context.Background(), request())
		if got.Class != controller.TransportRejected4xx || got.RawCode != code || got.KeyCollision != want {
			t.Errorf("%s: got %+v; want a refusal with collision %t", code, got, want)
		}
	}
}

// REQ-CAP-002, INV-03, INV-12: a request that cannot be written whole never reaches the connector, and says why.
func TestAWriteThatIsNotWholeIsNotSent(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*controller.DispatchRequest)
		raw    string
	}{
		"no principal":      {func(r *controller.DispatchRequest) { r.PrincipalID = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no key":            {func(r *controller.DispatchRequest) { r.IdempotencyKey = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no tenant":         {func(r *controller.DispatchRequest) { r.TenantID = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no descriptor":     {func(r *controller.DispatchRequest) { r.CapabilityID = "x.cap.other" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"unknown parameter": {func(r *controller.DispatchRequest) { r.Params["extra"] = "1" }, "UNKNOWN_PARAMETER"},
		"not UTF-8":         {func(r *controller.DispatchRequest) { r.Params["thing"] = "a\xff" }, "PARAMETER_NOT_ENCODABLE"}, // the encoder would replace it, and the value sent would not be the one the grant's hash covers
		"a list":            {func(r *controller.DispatchRequest) { r.Params["thing"] = []string{"a"} }, "PARAMETER_NOT_ENCODABLE"},
		"an object":         {func(r *controller.DispatchRequest) { r.Params["thing"] = map[string]any{} }, "PARAMETER_NOT_ENCODABLE"},
		"two versions": {func(r *controller.DispatchRequest) { // which one the write is conditional on would be a guess
			r.ExpectedFrom = append(r.ExpectedFrom, controller.TargetVersion{ResourceRef: r.TargetRef, VersionToken: "v8"})
		}, "TWO_EXPECTED_VERSIONS"},
		"no version": {func(r *controller.DispatchRequest) { r.ExpectedFrom = nil }, "NO_EXPECTED_VERSION"}, // a governed write is conditional (REQ-EXE-004)
	} {
		a := &applier{answer: `{}`}
		req := request()
		c.change(&req)
		got := bridge.ConnectorDispatcher{Table: governedTable(t), Connector: a}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportDefect || got.RawCode != c.raw || len(a.got) != 0 {
			t.Errorf("%s: got %+v after %d writes, want the defect %s and none", name, got, len(a.got), c.raw)
		}
	}
}

func TestNothingIsSentWithoutADescriptorAParameterTheDescriptorKnowsOrASlot(t *testing.T) {
	cases := map[string]func(*controller.DispatchRequest){
		"unmapped capability": func(r *controller.DispatchRequest) { r.CapabilityID = "x.cap.other" },
		"unknown parameter":   func(r *controller.DispatchRequest) { r.Params = map[string]any{"thing": "T1", "extra": 1} },
		"no slot":             func(r *controller.DispatchRequest) { r.SlotKey = "" },
		"no target":           func(r *controller.DispatchRequest) { r.TargetRef = "" },
	}
	for name, mutate := range cases {
		a := &applier{answer: `{}`}
		r := request()
		mutate(&r)
		got := bridge.ConnectorDispatcher{Table: governedTable(t), Connector: a}.Dispatch(context.Background(), r)
		if got.Class != controller.TransportDefect || len(a.got) != 0 {
			t.Errorf("%s: %+v, %d applies", name, got, len(a.got))
		}
	}
	if got := (bridge.ConnectorDispatcher{Table: governedTable(t)}).Dispatch(context.Background(), request()); got.Class != controller.TransportDefect {
		t.Errorf("no connector: %+v", got)
	}
}
