package hold

// ReasonEventCapFull is the reason a further event on one hold is refused when the hold already holds the most the deployment allows.
const ReasonEventCapFull = "hold_event_cap_full"

// EventLimits is the cap on the events one hold may carry. The value is configuration with no default in code (AGENT-16, AGENT-28): the
// Founder has not decided it, and it is not wired into any route (TRU-14, A2381 O4).
type EventLimits struct {
	MaxEventsPerHold int
}

// Validate refuses a cap that is not positive; a missing value is never replaced by a default.
func (l EventLimits) Validate() error {
	if l.MaxEventsPerHold <= 0 {
		return ErrLimitNotSet
	}
	return nil
}

// AdmitEvent says whether one more event fits on a hold that now holds `held` events. It fails closed: an unset cap or a negative count admits nothing.
func AdmitEvent(l EventLimits, held int) Decision {
	if l.Validate() != nil || held < 0 || held >= l.MaxEventsPerHold {
		return Decision{Reason: ReasonEventCapFull}
	}
	return Decision{Admitted: true}
}
