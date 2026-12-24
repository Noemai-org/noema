package tripwire

import "errors"

// ErrObservation: a count that cannot be a count.
var ErrObservation = errors.New("tripwire: the observation is not a count")

// Bounds are the contract's own bounds of a rule document.
type Bounds struct {
	IDPattern                                                   string
	IDMaxLength, Threshold, WindowMS, DistinctPrincipals, Rules int
}

// ContractBounds returns the bounds the loader holds.
func ContractBounds() Bounds { return Bounds{} }

// SignalDecision says whether a signal can fire a rule today, and why.
type SignalDecision struct {
	Signal  string
	CanFire bool
	Why     string
}

// SignalDecisions returns the decision on every signal.
func SignalDecisions() []SignalDecision { return nil }
