package bridge

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// BoundDispatcher lets the pack's descriptor decide whether a capability is dispatched at all (REQ-EXE-011, REQ-CAP-002; INV-03, INV-14; A1047). The binding table is built from the
// descriptors of the verified pack (binding.FromDescriptor). A capability with no descriptor makes no call (NO_ADAPTER_FOR_CAPABILITY) and a parameter outside the descriptor's param_map
// makes none (UNKNOWN_PARAMETER); both are adapter defects, as in CaseDispatcher, never a call. With no table or no dispatcher below there is no call either. A request the table
// resolves is passed to Next unchanged: Next still reads the capability's own parameter names, and the table's connector operation and renamed parameters are used by the generic
// connector port that replaces Next's per-capability switch (EXE-16, after G1), not here.
type BoundDispatcher struct {
	Table *binding.Table
	Next  controller.Dispatcher
}

var _ controller.Dispatcher = BoundDispatcher{}

// Dispatch implements controller.Dispatcher.
func (d BoundDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if d.Table == nil || d.Next == nil {
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	}
	if _, err := d.Table.Resolve(req.CapabilityID, req.Params); err != nil {
		if errors.Is(err, binding.ErrUnknownParam) {
			return defect("UNKNOWN_PARAMETER")
		}
		if errors.Is(err, binding.ErrValueHash) {
			return defect("MISSING_VALUE_HASH")
		}
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	}
	return d.Next.Dispatch(ctx, req)
}
