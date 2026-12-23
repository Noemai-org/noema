package alerting

// attempts.go: STUB of the red commit (UND-07). It registers and counts nothing.

import (
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// MetricProhibitedAttempt is the counter of REQ-INT-005 and REQ-CAP-002.
const MetricProhibitedAttempt = "noema_prohibited_attempt_total"

// Attempts is a stub.
type Attempts struct{}

// NewAttempts is a stub.
func NewAttempts(*metrics.Registry) (*Attempts, error) { return &Attempts{}, nil }

// Observe is a stub.
func (a *Attempts) Observe(string, []chain.Row) (int, error) { return 0, nil }

// SetLive is a stub.
func (a *Attempts) SetLive(bool) error { return nil }
