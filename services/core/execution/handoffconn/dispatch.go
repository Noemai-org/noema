package handoffconn

import (
	"context"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// Dispatcher is not built.
type Dispatcher struct {
	Registry     *Registry
	ConnectorRef func(controller.DispatchRequest) string
}

// Dispatch is not built.
func (Dispatcher) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	return controller.TransportResult{}
}
