package finality

// The limits a governed write is held to (TRU-17 slice 3; REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; INV-32, INV-25; AGENT-16, A873). Every figure is Founder data in the verified pack, with an owner
// and a version: this file holds none and defaults none. The zero Limits is not a set of limits and admits nothing.

import (
	"errors"
	"fmt"
	"time"
)

// ReasonRateLimited is the reason code of a remedy refused for a per-principal or per-tenant limit (EC-U05).
const ReasonRateLimited = "RATE_LIMITED"

var (
	// ErrLimits is returned when the Limits are not a whole set: a missing or non-positive member. Nothing is admitted.
	ErrLimits = errors.New("finality: the limits are not a whole set")
	// ErrUnit is returned when the remedy is not in the unit of the limits.
	ErrUnit = errors.New("finality: the remedy is not in the unit of the limits")
	// ErrMagnitude is returned when the remedy is not positive or a usage figure is negative.
	ErrMagnitude = errors.New("finality: the remedy or the usage is not a valid magnitude")
	// ErrNoWatchWindow is returned when the pack declares no late-arrival watch window (A1187: no limits file, no remedy). It is an ErrLimits: a set without the window is not a whole set, so Admit
	// refuses the remedy before dispatch. No remedy runs without a watch, and the window has no default (AGENT-16).
	ErrNoWatchWindow = fmt.Errorf("%w: the pack declares no late-arrival watch window, so no remedy runs", ErrLimits)
)

// Limits are read by the caller from the verified pack. A magnitude is a bounded integer in one unit the pack declares (A1069, D3; M1, M3; a currency's minor unit is one kind); durations are
// whole seconds; the daily limits are per principal and per tenant.
type Limits struct {
	Unit                     string
	ApprovalAbove            int64 // a remedy strictly above this needs a CONFIRM
	ApprovalValiditySeconds  int64 // how long a CONFIRM stays valid from its request
	StepUpMaxAgeSeconds      int64 // how old an approver's step-up may be
	PrincipalRemediesPerDay  int64
	PrincipalMagnitudePerDay int64
	TenantMagnitudePerDay    int64
	// WatchWindowSeconds is how long the post-remedy watch of a remedy stays open: the pack's `late_arrival_watch_ms` (A1187), whole seconds. Zero is not a window.
	WatchWindowSeconds int64
}

// Usage is what a principal and a tenant have already used today, as read in the spend transaction and never cached. Every figure is zero or more.
type Usage struct {
	PrincipalRemedies  int64
	PrincipalMagnitude int64
	TenantMagnitude    int64
}

// Admission is the answer of Admit. Allowed is false when a limit would be passed, with Reason ReasonRateLimited. Confirm says the remedy is above the approval threshold: a person confirms it.
type Admission struct {
	Allowed bool
	Confirm bool
	Reason  string
}

// Validate refuses limits that are not a whole set. Zero is never a limit: a zero would switch a check off or admit nothing, and neither may come from a missing member.
func (l Limits) Validate() error {
	if l.Unit == "" || l.ApprovalAbove <= 0 || l.ApprovalValiditySeconds <= 0 || l.StepUpMaxAgeSeconds <= 0 ||
		l.PrincipalRemediesPerDay <= 0 || l.PrincipalMagnitudePerDay <= 0 || l.TenantMagnitudePerDay <= 0 {
		return ErrLimits
	}
	if l.WatchWindowSeconds <= 0 {
		return ErrNoWatchWindow
	}
	return nil
}

// WatchWindow is the window of a remedy's post-remedy watch, from the pack and from nothing else. Limits with no window return ErrNoWatchWindow: there is no default.
func (l Limits) WatchWindow() (time.Duration, error) {
	if l.WatchWindowSeconds <= 0 {
		return 0, ErrNoWatchWindow
	}
	return time.Duration(l.WatchWindowSeconds) * time.Second, nil
}

// Admit applies the limits to one remedy. It fails closed: invalid limits, a remedy in another unit, a remedy that is not positive and a negative usage return a typed error and admit
// nothing. A limit is inclusive: a remedy that reaches it exactly is allowed, one more is not. No sum is formed: each comparison subtracts the usage from the limit, so a usage near the top of
// int64 cannot wrap into an admission, and a usage already past a limit leaves a negative room that no positive remedy fits.
func Admit(l Limits, u Usage, remedy Magnitude) (Admission, error) {
	if err := l.Validate(); err != nil {
		return Admission{}, err
	}
	if remedy.Unit != l.Unit {
		return Admission{}, ErrUnit
	}
	if remedy.Value <= 0 || u.PrincipalRemedies < 0 || u.PrincipalMagnitude < 0 || u.TenantMagnitude < 0 {
		return Admission{}, ErrMagnitude
	}
	if u.PrincipalRemedies >= l.PrincipalRemediesPerDay ||
		remedy.Value > l.PrincipalMagnitudePerDay-u.PrincipalMagnitude || remedy.Value > l.TenantMagnitudePerDay-u.TenantMagnitude {
		return Admission{Reason: ReasonRateLimited}, nil
	}
	return Admission{Allowed: true, Confirm: remedy.Value > l.ApprovalAbove}, nil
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
