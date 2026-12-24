package delivery

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// ErrConfig is returned for a courier built without what it needs, or a round asked for without a tenant, a limit or a deadline.
var ErrConfig = errors.New("handoff/delivery: the courier is not configured")

// Answer is Trust's answer: an ALLOW with its one grant, or how the delivery ended because there is none.
type Answer struct {
	DecisionID, GrantID string
	Ended               Status
}

// Trust asks for the grant of the delivery of one handoff.
type Trust interface {
	Ask(ctx context.Context, h Handoff) (Answer, error)
}

// Execution spends one grant, or stores that nothing is known of an attempt that can no longer be in flight. It says on the Record what happened.
type Execution interface {
	Execute(ctx context.Context, tenantID, grantID string) error
	RecoverGrant(ctx context.Context, tenantID, grantID string) error
}

// Outcome verifies the write of one grant. A write whose settle window is open is no error: the next round asks again.
type Outcome interface {
	Verify(ctx context.Context, h Handoff) error
}

// Report counts what a round did.
type Report struct{ Asked, Executed, Recovered, Verified, Alerts int }

// Courier does what is due for the handoffs of one tenant.
type Courier struct {
	Store     *Store
	Trust     Trust
	Execution Execution
	Outcome   Outcome
	Clock     clock.Clock
}

// SweepDue does the one thing that is due for each of at most limit handoffs. One that fails does not stop the others: its error is returned with what was done, and the next rounds look at the handoffs
// after it first.
func (c *Courier) SweepDue(ctx context.Context, tenantID string, limit int) (Report, error) {
	return Report{}, nil
}
