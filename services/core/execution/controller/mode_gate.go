package controller

import "context"

// ModeAnswer is what the mode gate says about a grant's setting (TRU-21; REQ-TRU-017; SoT v1.18 §39 "Mode config is versioned data. Its version is bound into authorisation and revalidated at dispatch").
type ModeAnswer string

// The answers. Only ModeInForce lets the grant go on; every other value, including one nobody defined and the empty one, refuses it.
const (
	// ModeInForce: the setting the grant was issued under is still the one in force, at or above the mode it was bound to.
	ModeInForce ModeAnswer = "IN_FORCE"
	// ModeChanged: the capability's setting is another version than the grant's, the grant carries no binding to a setting, or the setting it names is not this tenant's capability. The case goes back to Trust.
	ModeChanged ModeAnswer = "CHANGED"
	// ModeInactive: the capability has no setting, or its setting is no longer in force (its window has closed).
	ModeInactive ModeAnswer = "INACTIVE"
)

// ModeGate is E6b (INV-17; REQ-TRU-017): the one question Execution asks about a capability's mode before it revalidates and spends a grant. Check reads fresh, for the grant's own tenant, and never
// from the grant's claims alone. An error means the setting could not be read, which counts as a refusal, as E6 does for the kill switch (fail closed).
//
// The target is read after E6b, so the spend reads the setting again, inside its own transaction (the store's ModeReader): a change that commits before the spend begins always stops the write.
//
// It is asked only before the spend. A write that is already dispatched is never asked: Recover, the find_effect recovery, the read-back and the verdict do not call it, so a downgrade never strands a
// dispatched write in OUTCOME_UNKNOWN (SoT §39 "Downgrade in flight").
type ModeGate interface {
	Check(ctx context.Context, g Grant) (ModeAnswer, error)
}

// modeVoid is E6b: the void reason a refused grant takes, or "" when the grant may go on. Called with Controller.Modes set.
func (c *Controller) modeVoid(ctx context.Context, g Grant) VoidReason {
	a, err := c.Modes.Check(ctx, g)
	if err != nil {
		return VoidWritesDisabled
	}
	return ModeVoidOf(a)
}

// ModeVoidOf is the void reason a mode answer gives a grant, or "" when the grant may go on. E6b and the spend (E8) both use it, so the two reads of the setting refuse a grant for the same reason.
func ModeVoidOf(a ModeAnswer) VoidReason {
	switch a {
	case ModeInForce:
		return ""
	case ModeChanged:
		return VoidBindingMismatch
	}
	return VoidWritesDisabled
}
