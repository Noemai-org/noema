package portread

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
)

// Circuits is the read side's circuit port (CAP-01, A1548; REQ-CAP-003; EC-E08): one circuit per tenant and read capability. The evidence side defines it, so it never imports execution;
// the composition adapts the circuits to it.
type Circuits interface {
	Allow(tenantID, capabilityID string) (CircuitPermit, error)
}

// CircuitPermit settles one read the circuit allowed: Done reports the source's health; Release gives the call back uncounted. Only the first of the two counts.
type CircuitPermit interface {
	Done(ok bool) error
	Release()
}

// readPermit is the read a circuit allowed, or none when the reader has no Circuits. Once settled it is never settled again.
type readPermit struct {
	p       CircuitPermit
	settled bool
}

// circuitAllow asks the circuit of the source's read capability for the session's tenant (INV-12). A refusal, or no circuit for that tenant and capability, is an error that wraps
// layer.ErrCircuitOpen: the read is not made, and the observation is CIRCUIT_OPEN (fail closed).
func (r *TransactionReader) circuitAllow(tenantID string, s Source) (*readPermit, error) {
	if r.Circuits == nil {
		return &readPermit{}, nil
	}
	p, err := r.Circuits.Allow(tenantID, s.ReadCapability)
	if err != nil || p == nil {
		return nil, fmt.Errorf("%sthe read of %s: %w", prefix, s.ID, layer.ErrCircuitOpen)
	}
	return &readPermit{p: p}, nil
}

// settle reports what the read said about the source (layer.HealthOf decides it); the generic port says "unavailable" as an error, never as an answer. A state change the circuit cannot record is the circuit's to report; the read's evidence stands either way.
func (g *readPermit) settle(err error) {
	if g.p == nil || g.settled {
		return
	}
	g.settled = true
	switch layer.HealthOf(err, false) {
	case layer.Healthy:
		_ = g.p.Done(true)
	case layer.Unhealthy:
		_ = g.p.Done(false)
	default:
		g.p.Release()
	}
}
