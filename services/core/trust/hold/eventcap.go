package hold

// ReasonEventCapFull is the reason a further event on one hold is refused when the hold already holds the most the deployment allows.
const ReasonEventCapFull = "HOLD_EVENT_CAP_FULL"

// EventLimits is the cap on the events one hold may carry. The value is configuration with no default in code (AGENT-16, AGENT-28): the
// Founder has not decided it, and it is not wired into any route (TRU-14, A2381 O4).
type EventLimits struct {
	MaxEventsPerHold   int // the most events one open hold carries, its ACTION_HELD included (R35)
	MaxEventsPerTenant int // the most events all of a tenant's open holds carry together
}

// Validate refuses a cap that is not positive; a missing value is never replaced by a default.
func (l EventLimits) Validate() error {
	if l.MaxEventsPerHold <= 0 || l.MaxEventsPerTenant <= 0 {
		return ErrLimitNotSet
	}
	return nil
}

// AdmitEvent says whether one more event fits on a hold that now holds `held` events. It fails closed: an unset cap or a negative count admits nothing.
func AdmitEvent(l EventLimits, held, tenantHeld int) Decision {
	if l.Validate() != nil || held < 0 || tenantHeld < 0 || held >= l.MaxEventsPerHold || tenantHeld >= l.MaxEventsPerTenant {
		return Decision{Reason: ReasonEventCapFull}
	}
	return Decision{Admitted: true}
}

// Terminal reports whether an event type closes a hold: HOLD_RELEASED, HOLD_REFUSED and HOLD_EXPIRED (R16). A terminal event is exempt from the cap (Founder configuration decision of
// 2 Jan 2027), so a hold that has reached its cap can always be closed.
func Terminal(eventType string) bool {
	switch eventType {
	case "HOLD_RELEASED", "HOLD_REFUSED", "HOLD_EXPIRED":
		return true
	}
	return false
}

// AdmitEventOf is AdmitEvent with the terminal-event exemption: a terminal event is admitted whatever the cap and the count, except that a negative count is a fault and admits nothing; any
// other event is refused at the cap, and for want of a cap.
func AdmitEventOf(l EventLimits, held, tenantHeld int, eventType string) Decision {
	if held < 0 || tenantHeld < 0 {
		return Decision{Reason: ReasonEventCapFull}
	}
	if Terminal(eventType) {
		return Decision{Admitted: true}
	}
	return AdmitEvent(l, held, tenantHeld)
}
