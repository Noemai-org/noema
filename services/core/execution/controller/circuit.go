package controller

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
