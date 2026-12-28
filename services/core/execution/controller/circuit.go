package controller

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
)

// Circuits is the circuit gate of E6 (CAP-01; REQ-CAP-003; EC-E08): one circuit per tenant and capability, built from the capability's descriptor limits. A call it refuses (an open
// circuit, a probe already in flight, or a capability with no circuit) is never dispatched: the grant is voided at E6, before revalidation and spend, so nothing is spent, written or sent.
type Circuits interface {
	Allow(tenantID, capabilityID string) (CircuitPermit, error)
}

// CircuitPermit settles one call the gate allowed. Done reports the target's health after the dispatch; Release gives the call back unsettled when the grant is voided between
// E6 and the dispatch (no call reached the target, so it counts neither way). Only the first of the two counts.
type CircuitPermit interface {
	Done(ok bool) error
	Release()
}

// gatePermit is the call E6 was allowed, or none when no gate is set. Once settled it is never released.
type gatePermit struct {
	p       CircuitPermit
	settled bool
}

// circuitAllow asks the tenant's circuit of the capability at E6. The reason is empty when the call may be made. It is CIRCUIT_OPEN when the circuit is open or a probe is in flight, and
// WRITES_DISABLED when there is no circuit for this tenant and capability or the gate cannot answer: no circuit is open then, and the write is refused all the same (fail closed). A nil gate means
// no circuit is consulted.
func (c *Controller) circuitAllow(tenantID, capabilityID string) (*gatePermit, VoidReason) {
	if c.Circuits == nil {
		return &gatePermit{}, ""
	}
	p, err := c.Circuits.Allow(tenantID, capabilityID)
	var open *breaker.OpenError
	switch {
	case errors.As(err, &open):
		return nil, VoidCircuitOpen
	case err != nil || p == nil:
		return nil, VoidWritesDisabled
	}
	return &gatePermit{p: p}, ""
}

// settle reports the target's health after the dispatch, read from Classify (the one place that decides what silence means): an outcome that is unknown (a timeout, a reset, a 5xx, no
// response, or a 2xx with no acknowledgement) is a failure of the target; an acknowledgement or a refusal by the target is a response. A failed-terminal result is a defect of our own
// adapter and says nothing about the target, so the call is given back unsettled. The breaker records any state change itself, failing closed if the record cannot be written; that
// failure is the recorder's to report, and the receipt of this dispatch is written either way.
// A dispatch the caller cut (callerLeft) and that has no answer says nothing about the target either: it is given back, and its receipt is OUTCOME_UNKNOWN all the same (INV-07).
func (g *gatePermit) settle(r TransportResult, callerLeft bool) {
	if g.p == nil || g.settled {
		return
	}
	g.settled = true
	switch Classify(r) {
	case StateOutcomeUnknown:
		if callerLeft {
			g.p.Release()
			return
		}
		_ = g.p.Done(false)
	case StateFailedTerminal:
		g.p.Release()
	default:
		_ = g.p.Done(true)
	}
}

// release gives back a call that was never dispatched, or whose dispatch panicked.
func (g *gatePermit) release() {
	if g.p == nil || g.settled {
		return
	}
	g.settled = true
	g.p.Release()
}
