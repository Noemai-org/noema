package bridge

import (
	"context"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// BoundDispatcher is not built yet.
type BoundDispatcher struct {
	Table *binding.Table
	Next  controller.Dispatcher
}

var _ controller.Dispatcher = BoundDispatcher{}

// Dispatch is not built yet.
func (BoundDispatcher) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	return controller.TransportResult{}
}
