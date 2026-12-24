package brake

import "time"

// Mark is the stored state of one brake, a scope row or the whole tenant's switch: whether it is engaged now, and the last moment it is known to have been engaged: the engage, or the clear that ended it (the epoch, 1970-01-01, for a scope never engaged).
type Mark struct {
	Scope         Scope
	Engaged       bool
	LastEngagedAt time.Time
}

// Stopped reports the first scope, in lock order, that stops a spend of a grant issued at issuedAt (EXE-12; A835). A scope stops it while it is engaged, and after a clear it still
// stops every grant issued at or before that moment: the engage voided the grants that were open, and a clear brings back neither them nor one issued while it was engaged. A grant issued
// after the clear is not stopped. A scope never engaged has the epoch for its last engage, which no grant predates. The two times are the database's own, so no clock of this process is read.
func Stopped(marks []Mark, capabilityID, principalID string, issuedAt time.Time) (Scope, bool) {
	for _, l := range LockOrder(capabilityID, principalID) {
		for _, m := range marks {
			if m.Scope.Kind != l.Kind || !Covers(m.Scope, capabilityID, principalID) {
				continue
			}
			if m.Engaged || !issuedAt.After(m.LastEngagedAt) {
				return m.Scope, true
			}
		}
	}
	return Scope{}, false
}
