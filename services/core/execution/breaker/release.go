package breaker

// Release gives an allowed call back unsettled: the caller made no call (CAP-01: a grant voided between the circuit gate and the dispatch). It counts neither as a success nor as
// a failure. A released probe frees the half-open slot, so the next call may probe. Only the first of Done and Release counts, and a permit from before a state change is ignored.
func (pm *Permit) Release() {
	pm.once.Do(func() {
		b := pm.b
		b.mu.Lock()
		defer b.mu.Unlock()
		if pm.gen == b.gen && pm.probe {
			b.probing = false
		}
	})
}
