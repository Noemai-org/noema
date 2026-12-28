package decide

// writesDisabled is the reason of a write that is asked for while the tenant's kill switch is on (T3).
const writesDisabled = "WRITES_DISABLED"

// StoppedByKillSwitch reports whether this is the decision the tenant's kill switch makes: UNKNOWN, reached before the evidence and the policy were evaluated, for that one reason (A2161, Interim). It is the only UNKNOWN
// that has a Decision Record.
func (d Decision) StoppedByKillSwitch() bool {
	return d.outcome == Unknown && !d.HasCompleteBasis() && len(d.reasons) == 1 && d.reasons[0].String() == writesDisabled
}
