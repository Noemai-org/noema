package connectorsdk

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Funcs makes a Connector from four functions. It is the adapter for a connector whose methods differ in shape from the interface (one that describes itself without a context, say), and
// for a wrapper that overrides one operation. A nil function answers as a connector that cannot: Describe and ReadState return an error, FindEffect answers NOT_YET_KNOWN and Apply answers
// REFUSED NOT_IMPLEMENTED (nothing sent).
type Funcs struct {
	DescribeFn   func(context.Context) (contracts.ActionConnectorV1DescribeResponse, error)
	ReadStateFn  func(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error)
	FindEffectFn func(context.Context, contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse
	ApplyFn      func(context.Context, contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse
}

var errNotImplemented = errors.New("sdk: the operation is not implemented")

// Describe implements Connector.
func (f Funcs) Describe(ctx context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	if f.DescribeFn == nil {
		return contracts.ActionConnectorV1DescribeResponse{}, errNotImplemented
	}
	return f.DescribeFn(ctx)
}

// ReadState implements Connector.
func (f Funcs) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	if f.ReadStateFn == nil {
		return contracts.ActionConnectorV1ReadStateResponse{}, errNotImplemented
	}
	return f.ReadStateFn(ctx, req)
}

// FindEffect implements Connector.
func (f Funcs) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	if f.FindEffectFn == nil {
		return NotYetKnown()
	}
	return f.FindEffectFn(ctx, req)
}

// Apply implements Connector.
func (f Funcs) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if f.ApplyFn == nil {
		return Refused("NOT_IMPLEMENTED")
	}
	return f.ApplyFn(ctx, req)
}
