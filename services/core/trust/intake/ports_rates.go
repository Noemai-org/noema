package intake

import (
	"context"
	"errors"
)

// The port of the per-principal rate check inside T11 (REQ-TRU-012; PERD 23.3 T11, REJECT RATE_LIMITED). It is defined here, by its consumer, so Trust imports no execution or pack
// package (INV-01, SoT 51). The adapter owns the limit (the capability descriptor's limits.rate_per_principal_per_hour, pack data) and the count; Trust holds no number.

// RateQuery asks whether one principal has used up the rate of one capability. The principal is the authenticated session's, never a value of the intent (INV-12).
type RateQuery struct {
	TenantID     string
	PrincipalID  string
	CapabilityID string
	// IntentID, IntentHash and SnapshotID name the evaluation that asks: the stored intent's and the request's evidence snapshot (A186's input). The adapter leaves the grants of
	// that very input out of its count, so a retry of a stored ALLOW is not over the rate because of its own grant (A662). An empty one leaves nothing out.
	IntentID, IntentHash, SnapshotID string
}

// ErrOverRate is what a Recorder answers, wrapped or not, when its own count inside the transaction that issues the grants would pass the declared rate (A1675). It rolled back:
// nothing is written and no grant exists. The evaluation ends in REJECT RATE_LIMITED, as T11 does when it sees the rate used up.
var ErrOverRate = errors.New("intake: the grants would pass the capability's hourly rate")

// Rates answers the rate question for a write (TRU-11, A1726; the optional field Service.Rates). It is never asked about a step of the handoff plan (A1968). A capability that declares no limit is not limited. An error is an error, never "not exceeded": T11 fails closed on it.
type Rates interface {
	Exceeded(ctx context.Context, q RateQuery) (bool, error)
}
