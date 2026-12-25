package casesource

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// Served is what the served packs say about the case system (EXE-16; REQ-EXE-011; INV-14).
type Served struct {
	// Bindings is the packs' own bindings to this system. A capability that is not in it is never sent and never revalidated; with none, nothing is.
	Bindings *binding.Table
	// Finished is the finished statuses of this system for a capability, by the pack that declares it (A2035). Every other status counts as open (A2036). With none there is no Revalidator (ErrNoFinished).
	Finished func(capabilityID string) packdoc.FinishedStatuses
}

// ErrNoClient is returned by a Site with no client of the case system, or no clock: the Dispatcher and the Revalidator are never built half (INV-03: no client, no call).
var ErrNoClient = errors.New("casesource: the site has no client of the case system")

// ErrNoFinished is returned for a Revalidator by a Site that was never told the packs' finished statuses: read without them, a case that is over would look open (INV-03, INV-19).
var ErrNoFinished = errors.New("casesource: the site was not told which statuses are finished")

// Site is the generic dispatcher and revalidator over one case system.
type Site struct {
	system   caseconnector.System
	bindings *binding.Table
	finished func(capabilityID string) packdoc.FinishedStatuses
}

var _ bridge.Site = Site{}

// Over is the site of a case system the caller holds the client of.
func Over(system caseconnector.System, served Served) Site {
	return Site{system: system, bindings: served.Bindings, finished: served.Finished}
}

// Dispatcher implements bridge.Site.
func (s Site) Dispatcher() (controller.Dispatcher, error) {
	if s.system.Case == nil {
		return nil, ErrNoClient
	}
	return bridge.ConnectorDispatcher{Table: s.bindings, Scope: scopeOf(s.system)}, nil
}

// Revalidator implements bridge.Site.
func (s Site) Revalidator() (controller.Revalidator, error) {
	if s.system.Case == nil || s.system.Clock == nil {
		return nil, ErrNoClient
	}
	if s.finished == nil {
		return nil, ErrNoFinished
	}
	return revalidator{site: s}, nil
}

// revalidator reads each planned write with the finished statuses of the pack that declares its capability: the scope of a write does not name the capability.
type revalidator struct{ site Site }

func (r revalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	system := r.site.system
	system.Finished = r.site.finished(step.CapabilityID)
	return bridge.ConnectorRevalidator{Table: r.site.bindings, Scope: scopeOf(system), Unread: caseconnector.Unread()}.Revalidate(ctx, g, step)
}

func scopeOf(system caseconnector.System) bridge.Scope {
	return func(principalID, command string, params map[string]contracts.ActionConnectorV1ApplyRequestParamsValue, timeout time.Duration) bridge.ScopedConnector {
		return system.For(principalID, command, params, timeout)
	}
}
