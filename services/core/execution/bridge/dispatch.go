package bridge

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/ports"
)

// Dispatcher is the Dispatcher of E9 over a connector (A1052, A1071 D5). It resolves the capability id of the request to its archetype through the pack's Bindings and hands the operation to the
// connector, which implements it. It makes exactly one connector call per Dispatch and never retries (REQ-EXE-006): the answer is reported as a transport class and Execution classifies it
// (REQ-EXE-007). A capability the pack did not bind, and an archetype the connector does not implement, are adapter defects, never calls: there is no callable path for them (REQ-CAP-002,
// INV-05). The Dispatcher names no capability id and no parameter: the pack binds the ids, and the connector validates its own parameters (INV-14).
type Dispatcher struct {
	Bindings  ports.Bindings
	Connector ports.ActionConnector
}

var _ controller.Dispatcher = Dispatcher{}

func defect(raw string) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: raw}
}

// Dispatch implements controller.Dispatcher.
func (d Dispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	arch, ok := d.Bindings.ArchetypeOf(req.CapabilityID)
	if !ok || d.Connector == nil || !d.Connector.Supports(arch) {
		return defect(ports.RawCodeNoAdapter)
	}
	tokens := make([]string, 0, len(req.ExpectedFrom))
	for _, v := range req.ExpectedFrom {
		tokens = append(tokens, v.VersionToken)
	}
	res := d.Connector.Perform(ctx, ports.ActionRequest{Archetype: arch, IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, PrincipalID: req.PrincipalID, TargetRef: req.TargetRef,
		ExpectedVersionTokens: tokens, Params: req.Params, Timeout: time.Duration(req.TimeoutMS) * time.Millisecond})
	return controller.TransportResult{Class: controller.TransportClass(res.Class), ExternalAck: res.ExternalAck, RawCode: res.RawCode, KeyCollision: res.KeyCollision}
}
