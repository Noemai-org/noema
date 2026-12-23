package intake

import "context"

// The port of the per-principal rate check inside T11 (REQ-TRU-012; PERD 23.3 T11, REJECT RATE_LIMITED). It is defined here, by its consumer, so Trust imports no execution or pack
// package (INV-01, SoT 51). The adapter owns the limit (the capability descriptor's limits.rate_per_principal_per_hour, pack data) and the count; Trust holds no number.

// RateQuery asks whether one principal has used up the rate of one capability. The principal is the authenticated session's, never a value of the intent (INV-12).
type RateQuery struct {
	TenantID     string
	PrincipalID  string
	CapabilityID string
	// ProposedByAgent is true for an intent a third-party agent proposed (Mode 2, BEN-39 P5b): the admitted intent's Agent, read by the intents adapter from the stored
	// document, never from the request (AGENT-09). The adapter may limit by it (A1726: the composed port limits Mode 2 writes only).
	ProposedByAgent bool
	// IntentID, IntentHash and SnapshotID name the evaluation that asks (the stored intent's and the request's, A186's input tuple).
	IntentID, IntentHash, SnapshotID string
}

// Rates answers the rate question for a write (the optional field Service.Rates). A capability that declares no limit is not limited. An error is an error, never "not exceeded": T11 fails closed on it.
type Rates interface {
	Exceeded(ctx context.Context, q RateQuery) (bool, error)
}
