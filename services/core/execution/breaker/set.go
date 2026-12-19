package breaker

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Key names one circuit: a tenant's capability. Circuits are never shared between tenants (INV-11) or between capabilities.
type Key struct {
	TenantID     string
	CapabilityID string
}

// Recorder records CIRCUIT_STATE_CHANGED for one circuit. It is called before the change lets any call through; an error undoes a change that would (see Notify).
type Recorder func(k Key, from, to State) error

// ErrNoCircuit is a call for which no circuit can exist: a capability whose descriptor gave no limits, or no tenant. It is a refusal, never a default circuit (AGENT-16).
var ErrNoCircuit = errors.New(errPrefix + "no circuit for this tenant and capability")

// Set holds one circuit per tenant and capability (CAP-01, REQ-CAP-003), each built on first use from that capability's descriptor limits and the pack's policy. Its state is
// protection, not a fact: it lives in this process, and the Record holds every change (Postgres stays the only authoritative store).
type Set struct {
	clk    clock.Clock
	limits map[string]Params
	pol    Policy
	rec    Recorder
	report ChangeRecorder // set by NewSetReporting; it replaces rec

	mu       sync.Mutex
	circuits map[Key]*Breaker
}

// NewSet builds an empty set. limits maps each capability to the Params its descriptor declares (ParamsOf, ParamsOfV3); every input is required and none has a default.
func NewSet(clk clock.Clock, limits map[string]Params, pol Policy, rec Recorder) (*Set, error) {
	switch {
	case clk == nil:
		return nil, errors.New(errPrefix + "a clock is required")
	case len(limits) == 0:
		return nil, errors.New(errPrefix + "the descriptors' limits are required")
	case pol.MinSamples <= 0 || pol.Cooldown <= 0:
		return nil, errors.New(errPrefix + "the policy needs positive MinSamples and Cooldown; there are no defaults")
	case rec == nil:
		return nil, errors.New(errPrefix + "a recorder of CIRCUIT_STATE_CHANGED is required")
	}
	own := make(map[string]Params, len(limits))
	for c, p := range limits {
		if c == "" || p.errorRate == nil || p.Window <= 0 || p.Timeout <= 0 {
			return nil, fmt.Errorf("%sthe limits of capability %q must come from ParamsOf", errPrefix, c)
		}
		own[c] = p
	}
	return &Set{clk: clk, limits: own, pol: pol, rec: rec, circuits: map[Key]*Breaker{}}, nil
}

// circuit is the tenant's circuit of the capability, built on first use.
func (s *Set) circuit(k Key) (*Breaker, error) {
	if k.TenantID == "" || k.CapabilityID == "" {
		return nil, ErrNoCircuit
	}
	p, ok := s.limits[k.CapabilityID]
	if !ok {
		return nil, ErrNoCircuit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.circuits[k]; ok {
		return b, nil
	}
	var b *Breaker
	var err error
	if s.report != nil {
		b, err = newBreaker(s.clk, p, s.pol, func(c Change) error { return s.report(k, c) })
	} else {
		b, err = New(s.clk, p, s.pol, func(from, to State) error { return s.rec(k, from, to) })
	}
	if err != nil {
		return nil, err
	}
	s.circuits[k] = b
	return b, nil
}

// Allow asks the tenant's circuit of the capability for one call: a Permit to settle with Done, an *OpenError while the circuit allows nothing, or ErrNoCircuit.
func (s *Set) Allow(tenantID, capabilityID string) (*Permit, error) {
	b, err := s.circuit(Key{TenantID: tenantID, CapabilityID: capabilityID})
	if err != nil {
		return nil, err
	}
	return b.Allow()
}

// State is the state of the tenant's circuit of the capability; a circuit not yet used is CLOSED, and one that cannot exist has no state ("").
func (s *Set) State(tenantID, capabilityID string) State {
	b, err := s.circuit(Key{TenantID: tenantID, CapabilityID: capabilityID})
	if err != nil {
		return ""
	}
	return b.State()
}

// Timeout is the capability's descriptor timeout, which the caller applies as a context deadline.
func (s *Set) Timeout(capabilityID string) (time.Duration, error) {
	p, ok := s.limits[capabilityID]
	if !ok {
		return 0, ErrNoCircuit
	}
	return p.Timeout, nil
}
