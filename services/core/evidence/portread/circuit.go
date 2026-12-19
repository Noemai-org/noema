package portread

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
