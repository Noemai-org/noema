package lapse

import "time"

// NextDue gives the time of the next lapse of an investigation and what it is: the instant at which Next first answers something other than None for the same facts, so a timer
// that sleeps until it and a Next that is asked then never disagree (AMB-05; INV-30). Where the options' end and dormancy fall at one instant, the options come first, as in Next.
// A state that never lapses has no due time and no action; facts that cannot be judged are ErrFacts, never "nothing is due" (INV-16). It reads no clock and no store.
func (c Config) NextDue(in Investigation) (time.Time, Action, error) {
	switch in.State {
	case "AWAITING_CLARIFICATION":
		if in.LastActivity.IsZero() {
			return time.Time{}, None, ErrFacts
		}
		dormantAt := in.LastActivity.Add(c.DormantAfter)
		// A zero OptionsIssued means no options are open (A798, as in Next): there is nothing to expire, so the next lapse is dormancy from the last activity.
		if !in.OptionsExpired && !in.OptionsIssued.IsZero() {
			if optionsAt := in.OptionsIssued.Add(c.OptionsTTL); !optionsAt.After(dormantAt) {
				return optionsAt, ExpireOptions, nil
			}
		}
		return dormantAt, GoDormant, nil
	case "DORMANT":
		if in.LastActivity.IsZero() {
			return time.Time{}, None, ErrFacts
		}
		return in.LastActivity.Add(c.ExpireAfter), ExpireDormant, nil
	}
	return time.Time{}, None, nil
}
