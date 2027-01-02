package decide

// SECURITY_SIGNAL (TRU-14, A2411, A2507; INV-01, INV-03): a typed input to Trust from deterministic detectors only, never a model. A proven signal is REFUSE, an unresolved one is HOLD. The decisions
// are fixed here, as the gate's are, so a caller cannot choose another outcome or reason for a signal.

// RefuseOnSecuritySignal is the REJECT a proven signal gives: the one core reason SECURITY_SIGNAL, at the first gate that may refuse (T4), with no authority layer evaluated.
func RefuseOnSecuritySignal(intentVersion int) (Decision, error) {
	reason, err := Core(ReasonSecuritySignal)
	if err != nil {
		return Decision{}, err
	}
	return build(Reject, intentVersion, gateTable[T4Capability].layers, []ReasonCode{reason})
}

// HoldOnSecuritySignal is the UNKNOWN an unresolved signal gives (a HOLD): the one core reason SECURITY_SIGNAL, reached before the evidence and the policy were evaluated, at T3 as the kill switch's
// stop is. Nothing is granted and nothing is dispatched.
func HoldOnSecuritySignal(intentVersion int) (Decision, error) {
	reason, err := Core(ReasonSecuritySignal)
	if err != nil {
		return Decision{}, err
	}
	return build(Unknown, intentVersion, gateTable[T3WritesEnabled].layers, []ReasonCode{reason})
}

// HeldBySecuritySignal reports whether this is the hold an unresolved signal makes: UNKNOWN, reached before the evidence and the policy, for that one reason. Like the kill switch's stop, it is the one
// other UNKNOWN that has a Decision Record.
func (d Decision) HeldBySecuritySignal() bool {
	return d.outcome == Unknown && !d.HasCompleteBasis() && len(d.reasons) == 1 && d.reasons[0].String() == ReasonSecuritySignal
}
