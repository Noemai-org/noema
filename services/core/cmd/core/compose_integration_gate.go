package main

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/integrationdoc"
)

// compose_integration_gate.go puts the integration contract's capability classes in front of the write route (PCK-07; REQ-CAP-002, REQ-CAP-007; INV-05, INV-14; BD-08; A1073, A2384). The class table is the
// contract's (integration-contract.v3 capability_classes), read through platform/integrationdoc; nothing here names a capability, an industry or a system. A capability the contract does not make
// callable (no class, or ORIGINATES_VALUE_TRANSFER) has no callable path: it is never dispatched, and a governed capability the contract does not make callable stops the process from starting.

// EnvIntegrationContract is the file holding the deployment's integration contract (integration-contract.v3). It is optional: with it unset the route is the one the pack's governed capabilities
// define, as before. Set, the file must load, or the process does not start (fail closed; OD-P-353).
const EnvIntegrationContract = "NOEMA_INTEGRATION_CONTRACT_FILE"

var errNotCallable = errors.New("cmd/core: a governed capability is not callable under the integration contract")

// integrationGate is a loaded integration contract used as the write route's class gate.
type integrationGate struct{ doc *integrationdoc.Document }

// newIntegrationGate loads the contract. The error never carries the document.
func newIntegrationGate(raw []byte) (*integrationGate, error) {
	d, err := integrationdoc.Load(raw)
	if err != nil {
		return nil, err
	}
	return &integrationGate{doc: d}, nil
}

// integrationGateFrom reads the contract the setting names. It returns no gate and no error when the setting is unset. A file that cannot be read or loaded is an error that names the setting
// and carries no path (AGENT-13).
func integrationGateFrom(env Env) (*integrationGate, error) {
	if env.Getenv == nil {
		return nil, nil
	}
	path := env.Getenv(EnvIntegrationContract)
	if path == "" {
		return nil, nil
	}
	if env.ReadFile == nil {
		return nil, fmt.Errorf("cmd/core: %s: the integration contract cannot be read", EnvIntegrationContract)
	}
	raw, err := env.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: the integration contract cannot be read", EnvIntegrationContract)
	}
	g, err := newIntegrationGate(raw)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: the integration contract cannot be loaded: %w", EnvIntegrationContract, err)
	}
	return g, nil
}

// requireCallable is the start-up check: every governed capability must be callable under the contract. It names the first few that are not, in a fixed order.
func (g *integrationGate) requireCallable(governed map[string]bool) error {
	var bad []string
	for id := range governed {
		if !g.doc.Callable(id) {
			bad = append(bad, id)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return fmt.Errorf("%w: %v", errNotCallable, bad)
}

// guard puts the gate in front of a dispatcher: a capability that is not callable is a defect, and nothing is sent.
func (g *integrationGate) guard(inner controller.Dispatcher) controller.Dispatcher {
	return gatedDispatcher{doc: g.doc, inner: inner}
}

type gatedDispatcher struct {
	doc   *integrationdoc.Document
	inner controller.Dispatcher
}

// Dispatch implements controller.Dispatcher.
func (d gatedDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	if !d.doc.Callable(req.CapabilityID) {
		return controller.TransportResult{Class: controller.TransportDefect, RawCode: "CAPABILITY_NOT_CALLABLE"}
	}
	return d.inner.Dispatch(ctx, req)
}
