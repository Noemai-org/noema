package breaker

// Release gives an allowed call back unsettled: the caller made no call (CAP-01: a grant voided between the circuit gate and the dispatch).
func (pm *Permit) Release() {}
