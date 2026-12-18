package breaker

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Key names one circuit: a tenant's capability (INV-11: one tenant's failures never open another's).
type Key struct {
	TenantID     string
	CapabilityID string
}

// Recorder records CIRCUIT_STATE_CHANGED for one circuit.
type Recorder func(k Key, from, to State) error

// Set holds one circuit per tenant and capability (CAP-01, REQ-CAP-003).
type Set struct{}

// NewSet builds an empty set.
func NewSet(clk clock.Clock, limits map[string]Params, pol Policy, rec Recorder) (*Set, error) {
	return nil, errors.New(errPrefix + "the set is not built yet")
}

// Allow asks the tenant's circuit of the capability for one call.
func (s *Set) Allow(tenantID, capabilityID string) (*Permit, error) {
	return nil, errors.New(errPrefix + "the set is not built yet")
}

// State is the state of the tenant's circuit of the capability.
func (s *Set) State(tenantID, capabilityID string) State { return "" }

// Timeout is the capability's descriptor timeout.
func (s *Set) Timeout(capabilityID string) (time.Duration, error) {
	return 0, errors.New(errPrefix + "the set is not built yet")
}
