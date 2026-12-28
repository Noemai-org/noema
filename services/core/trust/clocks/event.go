package clocks

// EventPayload is the payload of the SLA_EVALUATED Record event, sla-evaluated-payload.v2 (TRU-06; PERD 23.5, 32.2; A1862, A1887, A1975): the clock, its label, the phase, the times in Unix
// seconds, the elapsed and remaining seconds. Nothing is derived from the phase here or anywhere else in Trust: who takes a matter is not Trust's to say. Members with no value are left out: a
// clock with no anchor has no started_at, deadline_at or remaining (never assumed). Numbers are int64 and the rest strings, so the canonical form holds integers only (PERD 32.1).
func (s Status) EventPayload() map[string]any {
	p := map[string]any{
		"clock_id": string(s.ClockID),
		"label":    string(s.Label),
		"phase":    string(s.Phase),
		"elapsed":  s.Elapsed,
	}
	if s.StartedAt != nil {
		p["started_at"] = *s.StartedAt
	}
	if s.DeadlineAt != nil {
		p["deadline_at"] = *s.DeadlineAt
	}
	if s.Remaining != nil {
		p["remaining"] = *s.Remaining
	}
	return p
}
