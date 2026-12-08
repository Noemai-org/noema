package finality

// The limits a governed write is held to (TRU-17 slice 3; REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; INV-32, INV-25; AGENT-16, A873). Every figure is Founder data in the verified pack, with an owner
// and a version: this file holds none and defaults none. The zero Limits is not a set of limits and admits nothing.

import (
	"errors"
	"time"
)

// ReasonRateLimited is the reason code of a remedy refused for a per-principal or per-tenant limit (EC-U05).
const ReasonRateLimited = "RATE_LIMITED"

var (
	// ErrLimits is returned when the Limits are not a whole set: a missing or non-positive member. Nothing is admitted.
	ErrLimits = errors.New("finality: the limits are not a whole set")
	// ErrCurrency is returned when the remedy is not in the limits' currency.
	ErrCurrency = errors.New("finality: the remedy is not in the currency of the limits")
	// ErrAmount is returned when the remedy is not positive or a usage figure is negative.
	ErrAmount = errors.New("finality: the remedy or the usage is not a valid amount")
)

// Limits are read by the caller from the verified pack. Money is integer minor units in one currency (M1, M3); durations are whole seconds; the daily limits are per principal and per tenant.
type Limits struct {
	Currency                  string
	ApprovalAboveMinor        int64 // a remedy strictly above this needs a CONFIRM
	ApprovalValiditySeconds   int64 // how long a CONFIRM stays valid from its request
	StepUpMaxAgeSeconds       int64 // how old an approver's step-up may be
	PrincipalRemediesPerDay   int64
	PrincipalValuePerDayMinor int64
	TenantValuePerDayMinor    int64
}

// Usage is what a principal and a tenant have already used today, as read in the spend transaction and never cached. Every figure is zero or more.
type Usage struct {
	PrincipalRemedies   int64
	PrincipalValueMinor int64
	TenantValueMinor    int64
}

// Admission is the answer of Admit. Allowed is false when a limit would be passed, with Reason ReasonRateLimited. Confirm says the remedy is above the approval threshold: a person confirms it.
type Admission struct {
	Allowed bool
	Confirm bool
	Reason  string
}

// Validate refuses limits that are not a whole set. Zero is never a limit: a zero would switch a check off or admit nothing, and neither may come from a missing member.
func (l Limits) Validate() error {
	if l.Currency == "" || l.ApprovalAboveMinor <= 0 || l.ApprovalValiditySeconds <= 0 || l.StepUpMaxAgeSeconds <= 0 ||
		l.PrincipalRemediesPerDay <= 0 || l.PrincipalValuePerDayMinor <= 0 || l.TenantValuePerDayMinor <= 0 {
		return ErrLimits
	}
	return nil
}

// Admit applies the limits to one remedy. It fails closed: invalid limits, a remedy in another currency, a remedy that is not positive and a negative usage return a typed error and admit
// nothing. A limit is inclusive: a remedy that reaches it exactly is allowed, one unit more is not. No sum is formed: each comparison subtracts the usage from the limit, so a usage near the top of
// int64 cannot wrap into an admission, and a usage already past a limit leaves a negative room that no positive remedy fits.
func Admit(l Limits, u Usage, remedy Amount) (Admission, error) {
	if err := l.Validate(); err != nil {
		return Admission{}, err
	}
	if remedy.Currency != l.Currency {
		return Admission{}, ErrCurrency
	}
	if remedy.Minor <= 0 || u.PrincipalRemedies < 0 || u.PrincipalValueMinor < 0 || u.TenantValueMinor < 0 {
		return Admission{}, ErrAmount
	}
	if u.PrincipalRemedies >= l.PrincipalRemediesPerDay ||
		remedy.Minor > l.PrincipalValuePerDayMinor-u.PrincipalValueMinor || remedy.Minor > l.TenantValuePerDayMinor-u.TenantValueMinor {
		return Admission{Reason: ReasonRateLimited}, nil
	}
	return Admission{Allowed: true, Confirm: remedy.Minor > l.ApprovalAboveMinor}, nil
}

// ApprovalDeadline is when a CONFIRM requested at the given time stops being valid. The zero time is returned for limits that are not a whole set.
func (l Limits) ApprovalDeadline(requested time.Time) time.Time {
	if l.Validate() != nil {
		return time.Time{}
	}
	return requested.Add(time.Duration(l.ApprovalValiditySeconds) * time.Second)
}

// StepUpFresh says whether an approver's step-up, done at authenticatedAt, still counts at now. A step-up that never happened, one dated in the future and any step-up under limits that are not a
// whole set do not count.
func (l Limits) StepUpFresh(authenticatedAt, now time.Time) bool {
	if l.Validate() != nil || authenticatedAt.IsZero() || authenticatedAt.After(now) {
		return false
	}
	return now.Sub(authenticatedAt) <= time.Duration(l.StepUpMaxAgeSeconds)*time.Second
}
