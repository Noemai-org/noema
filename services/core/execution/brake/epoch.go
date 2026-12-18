package brake

import "time"

// Mark is the stored state of one scope row: whether it is engaged now, and when it was last engaged (the epoch, 1970-01-01, for a scope never engaged).
type Mark struct {
	Scope         Scope
	Engaged       bool
	LastEngagedAt time.Time
}

// Stopped reports the first scope, in lock order, that stops a spend of a grant issued at issuedAt (EXE-12; A835). Stub: the red commit of the epoch rule.
func Stopped(marks []Mark, capabilityID, principalID string, issuedAt time.Time) (Scope, bool) {
	return Scope{}, false
}
