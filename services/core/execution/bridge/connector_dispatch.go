package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/ports"
)

// Applier is the connector's write: one apply, as action-connector.v1 defines it, and the core's generic ActionConnector port (A1052). A connector built from binding data satisfies it. It is a port of
// plain contract types, so this package imports no adapter (INV-14).
type Applier = ports.ActionConnector

// ConnectorDispatcher is the generic dispatcher of a governed write (GW1, A1320; REQ-EXE-006, REQ-EXE-007, REQ-EXE-011; INV-03, INV-07, INV-12), the generic connector port that
// replaced the per-capability case switch (EXE-16). The pack's descriptor decides the connector command and the parameter names (Table.Resolve); the grant decides the subject, the key, the slot and the expected
// version; nothing is read from anywhere else. One call sends one apply and never retries. A descriptor, a parameter or a slot that is missing sends nothing (an adapter defect), and an answer that is not
// one of the contract's is NO_RESPONSE: the outcome is unknown, never a refusal.
type ConnectorDispatcher struct {
	Table     *binding.Table
	Connector Applier
}

var _ controller.Dispatcher = ConnectorDispatcher{}

// keyConflict is the code a target refuses a key with when it has already seen the key with another payload (EC-E06).
const keyConflict = "IDEMPOTENCY_CONFLICT"

// defect is a request that was not sent.
func defect(raw string) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: raw}
}

// resolveDefect is the raw code of a request the binding table refuses. Nothing was sent.
func resolveDefect(err error) controller.TransportResult {
	switch {
	case errors.Is(err, binding.ErrUnknownParam):
		return defect("UNKNOWN_PARAMETER")
	case errors.Is(err, binding.ErrValueHash):
		return defect("MISSING_VALUE_HASH")
	}
	return defect("NO_ADAPTER_FOR_CAPABILITY")
}

// encodeParams encodes the resolved parameters. Only the value types of a plan are taken (a string, an integer, a boolean, null), and text that is not UTF-8 is refused: the encoder would replace
// it, and the value sent would not be the value the grant's hash covers.
func encodeParams(in map[string]any) (map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, bool) {
	out := make(map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, len(in))
	for name, v := range in {
		switch x := v.(type) {
		case nil, bool, int, int64:
		case string:
			if !utf8.ValidString(x) {
				return nil, false
			}
		default:
			return nil, false
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, false
		}
		out[name] = b
	}
	return out, true
}

// Dispatch implements controller.Dispatcher.
func (d ConnectorDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if d.Table == nil || d.Connector == nil || req.TargetRef == "" || req.SlotKey == "" || req.IdempotencyKey == "" || req.TenantID == "" || req.PrincipalID == "" {
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	}
	op, err := d.Table.Resolve(req.CapabilityID, req.Params)
	if err != nil {
		return resolveDefect(err)
	}
	params, ok := encodeParams(op.Params)
	if !ok {
		return defect("PARAMETER_NOT_ENCODABLE")
	}
	var expected string
	for _, v := range req.ExpectedFrom {
		if v.ResourceRef != req.TargetRef || v.VersionToken == "" {
			continue
		}
		if expected != "" {
			return defect("TWO_EXPECTED_VERSIONS") // which one the write is conditional on would be a guess
		}
		expected = v.VersionToken
	}
	if expected == "" {
		return defect("NO_EXPECTED_VERSION") // a governed write is conditional (REQ-EXE-004)
	}
	return fromApply(d.Connector.Apply(ctx, contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: contracts.CommonV1TenantId(req.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(req.TargetRef), Command: op.Name, IdempotencyKey: contracts.CommonV1IdempotencyKeyId(req.IdempotencyKey), ExpectedVersion: expected, SlotKey: req.SlotKey, Params: params}))
}

// fromApply reads the connector's answer as the transport class it is (PERD 27.1). An answer that fits no option of the contract is silence.
func fromApply(raw contracts.ActionConnectorV1ApplyResponse) controller.TransportResult {
	var head struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return controller.TransportResult{Class: controller.TransportNoResponse}
	}
	switch head.Result {
	case "APPLIED":
		var a contracts.ActionConnectorV1ApplyResponseOption1
		if json.Unmarshal(raw, &a) == nil {
			return controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: a.Effect.EffectRef}
		}
	case "DUPLICATE":
		var a contracts.ActionConnectorV1ApplyResponseOption2
		if json.Unmarshal(raw, &a) == nil {
			return controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: a.Existing.EffectRef}
		}
	case "VERSION_CONFLICT":
		var a contracts.ActionConnectorV1ApplyResponseOption3
		if json.Unmarshal(raw, &a) == nil {
			return controller.TransportResult{Class: controller.TransportVersionConflict}
		}
	case "REFUSED":
		var a contracts.ActionConnectorV1ApplyResponseOption4
		if json.Unmarshal(raw, &a) == nil {
			return controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: a.Code, KeyCollision: a.Code == keyConflict}
		}
	case "TRANSPORT_UNKNOWN":
		var a contracts.ActionConnectorV1ApplyResponseOption5
		if json.Unmarshal(raw, &a) == nil {
			switch a.TransportClass {
			case contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT:
				return controller.TransportResult{Class: controller.TransportTimeout}
			case contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET:
				return controller.TransportResult{Class: controller.TransportConnectionReset}
			case contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR:
				return controller.TransportResult{Class: controller.TransportServer5xx}
			}
		}
	}
	return controller.TransportResult{Class: controller.TransportNoResponse}
}
