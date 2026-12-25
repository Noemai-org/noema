package awskms

import (
	"context"
	"errors"
	"sort"
	"time"
)

// RotationOverdue is true when a key created at created is not in force at now under interval: older than the interval, dated after now (a clock jump or a wrong date is not a fresh key), with no
// creation time, or with an interval that is not above zero. A key of exactly the interval's age is in force. It is the rule of trust/keycustody, written once here for the alert and the report.
func RotationOverdue(created, now time.Time, interval time.Duration) bool {
	if interval <= 0 || created.IsZero() || now.IsZero() || created.After(now) {
		return true
	}
	return now.Sub(created) > interval
}

// OverdueIdentities are the identities, in order, whose key in force is overdue or unknown at now: the ones the alert names and the ones that keep GOVERNED at ASSISTED on a real tenant.
func OverdueIdentities(created map[string]time.Time, identities []string, now time.Time, interval time.Duration) []string {
	var out []string
	for _, id := range identities {
		c, ok := created[id]
		if !ok || RotationOverdue(c, now, interval) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// ActiveKeyCreated is when the key in force of each identity was created, read from the service: the highest key version of the settings, and only if it is Enabled. An identity whose key is not
// enabled or cannot be read is absent from the answer, never given a date, and the error says some could not be read; the caller feeds the map to trust/keycustody, which refuses an absent identity.
func (a *Admin) ActiveKeyCreated(ctx context.Context, s Settings) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	var errs []error
	for identity := range s.Identities {
		keyID, ref := s.Newest(identity)
		if keyID == "" {
			continue
		}
		info, err := a.Describe(ctx, ref)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if info.State == "Enabled" {
			out[identity] = info.Created
		}
	}
	return out, errors.Join(errs...)
}
