package finality_test

// TRU-17 slice 3 (REQ-TRU-014, REQ-TRU-015, REQ-TRU-012; INV-32, INV-25; AGENT-16, A873): the limits a governed write is held to are pack data. The package holds no value: Limits is filled by the
// caller from the verified pack (Founder data with owner and version), has no default, and the zero Limits refuses everything. SYNTHETIC: every figure below is the Founder's synthetic starting
// point of A873 (FD-4, FD-5, FD-18), written here as TEST data only; the code carries none of them. Money is integer minor units (minor units): 1 major is 100 minor units.

import (
	"errors"
	"math"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

const major int64 = 100

func a873() finality.Limits {
	return finality.Limits{
		Currency:                  "NGN",
		ApprovalAboveMinor:        1_000_000 * major,
		ApprovalValiditySeconds:   15 * 60,
		StepUpMaxAgeSeconds:       5 * 60,
		PrincipalRemediesPerDay:   3,
		PrincipalValuePerDayMinor: 5_000_000 * major,
		TenantValuePerDayMinor:    50_000_000 * major,
	}
}

func inCur(minor int64) finality.Amount { return finality.Amount{Minor: minor, Currency: "NGN"} }

// The annex's boundary (§8): a remedy of exactly the threshold is autonomous, one unit above it is CONFIRM.
func TestApprovalIsRequiredStrictlyAboveTheThreshold(t *testing.T) {
	l := a873()
	for _, c := range []struct {
		minor   int64
		confirm bool
	}{
		{1_000_000*major - 1, false}, {1_000_000 * major, false}, {1_000_000*major + 1, true}, {1_000_001 * major, true}, {5_000_000 * major, true},
	} {
		a, err := finality.Admit(l, finality.Usage{}, inCur(c.minor))
		if err != nil || !a.Allowed || a.Confirm != c.confirm {
			t.Errorf("%d: %+v, %v; want allowed, confirm %v", c.minor, a, err, c.confirm)
		}
	}
}

// REQ-TRU-012, EC-U05: three remedies and 5,000,000 major a day per principal; the limit itself is allowed, one more is RATE_LIMITED.
func TestThePrincipalsDailyLimitsAreInclusive(t *testing.T) {
	l := a873()
	for _, c := range []struct {
		u       finality.Usage
		amount  int64
		allowed bool
	}{
		{finality.Usage{PrincipalRemedies: 2}, 100 * major, true},
		{finality.Usage{PrincipalRemedies: 3}, 100 * major, false},
		{finality.Usage{PrincipalRemedies: 0, PrincipalValueMinor: 4_000_000 * major}, 1_000_000 * major, true},
		{finality.Usage{PrincipalRemedies: 0, PrincipalValueMinor: 4_000_000 * major}, 1_000_000*major + 1, false},
		{finality.Usage{PrincipalRemedies: 1, PrincipalValueMinor: 5_000_000 * major}, 1, false},
	} {
		a, err := finality.Admit(l, c.u, inCur(c.amount))
		if err != nil || a.Allowed != c.allowed || (!c.allowed && a.Reason != finality.ReasonRateLimited) {
			t.Errorf("%+v %d: %+v, %v; want allowed %v", c.u, c.amount, a, err, c.allowed)
		}
	}
}

// FD-5: 50,000,000 major a day per tenant; the limit itself is allowed.
func TestTheTenantsDailyValueIsInclusive(t *testing.T) {
	l := a873()
	if a, err := finality.Admit(l, finality.Usage{TenantValueMinor: 49_000_000 * major}, inCur(1_000_000*major)); err != nil || !a.Allowed {
		t.Fatalf("at the limit: %+v, %v", a, err)
	}
	if a, err := finality.Admit(l, finality.Usage{TenantValueMinor: 49_000_000 * major}, inCur(1_000_000*major+1)); err != nil || a.Allowed || a.Reason != finality.ReasonRateLimited {
		t.Fatalf("one unit over: %+v, %v", a, err)
	}
}

// Fail closed: the zero Limits, a missing or non-positive member, a mismatched currency, a non-positive remedy and a negative usage are all refused with a typed error and admit nothing.
func TestAnythingThatIsNotAWholeSetOfLimitsAdmitsNothing(t *testing.T) {
	if _, err := finality.Admit(finality.Limits{}, finality.Usage{}, inCur(100)); !errors.Is(err, finality.ErrLimits) {
		t.Fatalf("the zero Limits: %v", err)
	}
	broken := map[string]func(*finality.Limits){
		"currency":     func(l *finality.Limits) { l.Currency = "" },
		"approval":     func(l *finality.Limits) { l.ApprovalAboveMinor = 0 },
		"validity":     func(l *finality.Limits) { l.ApprovalValiditySeconds = 0 },
		"step up":      func(l *finality.Limits) { l.StepUpMaxAgeSeconds = 0 },
		"remedies":     func(l *finality.Limits) { l.PrincipalRemediesPerDay = 0 },
		"principal":    func(l *finality.Limits) { l.PrincipalValuePerDayMinor = 0 },
		"tenant":       func(l *finality.Limits) { l.TenantValuePerDayMinor = 0 },
		"negative":     func(l *finality.Limits) { l.ApprovalAboveMinor = -1 },
		"validity neg": func(l *finality.Limits) { l.ApprovalValiditySeconds = -1 },
	}
	for name, f := range broken {
		l := a873()
		f(&l)
		if a, err := finality.Admit(l, finality.Usage{}, inCur(100)); !errors.Is(err, finality.ErrLimits) || a.Allowed {
			t.Errorf("%s: %+v, %v; want ErrLimits and nothing admitted", name, a, err)
		}
	}
	for name, c := range map[string]struct {
		u finality.Usage
		r finality.Amount
		e error
	}{
		"other currency":  {finality.Usage{}, finality.Amount{Minor: 100, Currency: "USD"}, finality.ErrCurrency},
		"zero remedy":     {finality.Usage{}, inCur(0), finality.ErrAmount},
		"negative remedy": {finality.Usage{}, inCur(-1), finality.ErrAmount},
		"negative usage":  {finality.Usage{PrincipalRemedies: -1}, inCur(100), finality.ErrAmount},
		"negative value":  {finality.Usage{TenantValueMinor: -1}, inCur(100), finality.ErrAmount},
	} {
		if a, err := finality.Admit(a873(), c.u, c.r); !errors.Is(err, c.e) || a.Allowed {
			t.Errorf("%s: %+v, %v; want %v", name, a, err, c.e)
		}
	}
}

// A usage near the top of int64 must not wrap into an admission.
func TestNoUsageWrapsIntoAnAdmission(t *testing.T) {
	a, err := finality.Admit(a873(), finality.Usage{TenantValueMinor: math.MaxInt64 - 10}, inCur(100))
	if err != nil || a.Allowed {
		t.Fatalf("%+v, %v", a, err)
	}
	a, err = finality.Admit(a873(), finality.Usage{PrincipalValueMinor: math.MaxInt64 - 10}, inCur(100))
	if err != nil || a.Allowed {
		t.Fatalf("%+v, %v", a, err)
	}
}

// FD-18: an approval is valid for the pack's time from the request; a step-up counts only within the pack's age and never from the future.
func TestApprovalValidityAndStepUpAgeAreThePacks(t *testing.T) {
	l := a873()
	req := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	if got := l.ApprovalDeadline(req); !got.Equal(req.Add(15 * time.Minute)) {
		t.Fatalf("deadline %v", got)
	}
	for _, c := range []struct {
		age   time.Duration
		fresh bool
	}{{0, true}, {5 * time.Minute, true}, {5*time.Minute + time.Second, false}, {-time.Second, false}} {
		if got := l.StepUpFresh(req.Add(-c.age), req); got != c.fresh {
			t.Errorf("age %v: fresh %v, want %v", c.age, got, c.fresh)
		}
	}
	if l.StepUpFresh(time.Time{}, req) {
		t.Fatal("a step-up that never happened is fresh")
	}
	if (finality.Limits{}).StepUpFresh(req, req) || !(finality.Limits{}).ApprovalDeadline(req).IsZero() {
		t.Fatal("the zero Limits has a step-up age or an approval deadline")
	}
}

// REQ-TRU-014 acceptance: no remedy pushes a value limit; a property over any usage and amount.
func TestAnAdmittedRemedyNeverTakesAnyLimitPastItself(t *testing.T) {
	l := a873()
	rapid.Check(t, func(t *rapid.T) {
		u := finality.Usage{
			PrincipalRemedies:   rapid.Int64Range(0, 6).Draw(t, "n"),
			PrincipalValueMinor: rapid.Int64Range(0, 6_000_000*major).Draw(t, "pv"),
			TenantValueMinor:    rapid.Int64Range(0, 60_000_000*major).Draw(t, "tv"),
		}
		r := rapid.Int64Range(1, 3_000_000*major).Draw(t, "r")
		a, err := finality.Admit(l, u, inCur(r))
		if err != nil {
			t.Fatal(err)
		}
		if a.Allowed && (u.PrincipalRemedies+1 > l.PrincipalRemediesPerDay || u.PrincipalValueMinor+r > l.PrincipalValuePerDayMinor || u.TenantValueMinor+r > l.TenantValuePerDayMinor) {
			t.Fatalf("admitted %d past a limit with %+v", r, u)
		}
		if !a.Allowed && u.PrincipalRemedies+1 <= l.PrincipalRemediesPerDay && u.PrincipalValueMinor+r <= l.PrincipalValuePerDayMinor && u.TenantValueMinor+r <= l.TenantValuePerDayMinor {
			t.Fatalf("refused %d inside every limit with %+v", r, u)
		}
		if a.Allowed != (a.Reason == "") {
			t.Fatalf("a reason on an admitted remedy or none on a refused one: %+v", a)
		}
	})
}
