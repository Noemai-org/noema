package bridge

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// scoped_connector.go lets the generic dispatcher and revalidator carry a write that is not governed: the create of a work item and the writes that follow it (EXE-16; REQ-EXE-003, REQ-EXE-004,
// REQ-EXE-007, REQ-EXE-011; INV-03, INV-07, INV-12, INV-14, INV-17; A1315, A1860). Such a write needs what the messages of action-connector.v1 have no member for: the grant's principal, the planned
// parameters at the fresh read, and the raw status beside the class. They are given as the scope of the connector, so every message stays the contract's own.

// ScopedConnector is a connector for one planned write.
//
// ReadState answers for that write: `version_token` is the version the write is conditional on, or NoVersion, and `state` holds each declared read as FactUnchanged or FactChanged.
//
// ApplyReport is the contract's apply answer with what the transport saw: its class, its raw code (REQ-EXE-007) and whether the target refused the key with another payload (EC-E06). The answer
// decides; the report only names it more closely (see refine).
type ScopedConnector interface {
	StateReader
	ApplyReport(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) (answer contracts.ActionConnectorV1ApplyResponse, class, rawCode string, keyCollision bool)
}

// Scope gives the connector of one planned write: the grant's principal (from the authenticated session, INV-12; never a parameter), the descriptor's command, the parameters under the connector's
// names, and the dispatch timeout (0 for a read, which the context bounds).
type Scope func(principalID, command string, params map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, timeout time.Duration) ScopedConnector

// NoVersion is the version of a write that is conditional on none. The contract requires a version on every message, and a create has none.
const NoVersion = "none"

// The two answers a scoped ReadState gives for a declared read. The connector compares, because the grant binds no fact value and the target's words are the connector's.
const (
	FactUnchanged = "unchanged"
	FactChanged   = "changed"
)

// FactName is the name a declared read has in `state`. Red: not built.
func FactName(read string) string { return read }

func (d ConnectorDispatcher) dispatchScoped(context.Context, controller.DispatchRequest) controller.TransportResult {
	return defect("NOT_BUILT")
}

func (r ConnectorRevalidator) revalidateScoped(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	return controller.Revalidation{}, errors.New("bridge: not built")
}
