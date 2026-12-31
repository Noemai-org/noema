package hold_test

// TRU-14 (A2381 O4; Founder order of 31 Dec 2026; REQ-TRU-010, REQ-STM-001): the ceiling on held actions. A hold takes a place among the holds of a tenant and of a principal, and a hold
// older than the maximum age is void. The values are the Founder-approved ones (100 per tenant, 10 per principal, 60 minutes) and are injected here: the package holds no default
// (AGENT-16, AGENT-28). Every value is SYNTHETIC test data (AGENT-25).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/hold"
)

func approved() hold.Limits {
	return hold.Limits{PerTenant: 100, PerPrincipal: 10, MaxAge: 60 * time.Minute}
}

func TestALimitLeftAtZeroIsRefusedAtConstruction(t *testing.T) { // no default in code
	for name, l := range map[string]hold.Limits{
		"tenant":    {PerTenant: 0, PerPrincipal: 10, MaxAge: time.Hour},
		"principal": {PerTenant: 100, PerPrincipal: 0, MaxAge: time.Hour},
		"age":       {PerTenant: 100, PerPrincipal: 10, MaxAge: 0},
		"negative":  {PerTenant: -1, PerPrincipal: 10, MaxAge: time.Hour},
	} {
		if err := l.Validate(); !errors.Is(err, hold.ErrLimitNotSet) {
			t.Fatalf("%s: want ErrLimitNotSet, got %v", name, err)
		}
	}
	if err := approved().Validate(); err != nil {
		t.Fatalf("the approved values are refused: %v", err)
	}
}

func TestTheHundredAndFirstHoldOfATenantIsRefusedAsSaturated(t *testing.T) {
	l := approved()
	if d := hold.Admit(l, hold.Counts{Tenant: 99, Principal: 0}); !d.Admitted {
		t.Fatalf("the hundredth hold is refused: %+v", d)
	}
	d := hold.Admit(l, hold.Counts{Tenant: 100, Principal: 0})
	if d.Admitted || d.Reason != hold.ReasonCeilingFull || d.Scope != hold.ScopeTenant {
		t.Fatalf("the hundred and first: want refused, hold_ceiling_full, tenant; got %+v", d)
	}
}

func TestTheEleventhHoldOfAPrincipalIsRefusedAsSaturated(t *testing.T) {
	l := approved()
	if d := hold.Admit(l, hold.Counts{Tenant: 50, Principal: 9}); !d.Admitted {
		t.Fatalf("the tenth hold is refused: %+v", d)
	}
	d := hold.Admit(l, hold.Counts{Tenant: 50, Principal: 10})
	if d.Admitted || d.Reason != hold.ReasonCeilingFull || d.Scope != hold.ScopePrincipal {
		t.Fatalf("the eleventh: want refused, hold_ceiling_full, principal; got %+v", d)
	}
}

func TestWhenBothAreFullTheTenantIsNamed(t *testing.T) {
	d := hold.Admit(approved(), hold.Counts{Tenant: 100, Principal: 10})
	if d.Admitted || d.Scope != hold.ScopeTenant {
		t.Fatalf("want the tenant named first; got %+v", d)
	}
}

func TestAHoldIsVoidAtItsMaximumAgeAndNotBefore(t *testing.T) {
	l := approved()
	made := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC) // SYNTHETIC
	if hold.Expired(l, made, made.Add(60*time.Minute-time.Nanosecond)) {
		t.Fatal("void a moment early")
	}
	if !hold.Expired(l, made, made.Add(60*time.Minute)) {
		t.Fatal("not void at the maximum age")
	}
	if !hold.Expired(l, made, made.Add(24*time.Hour)) {
		t.Fatal("not void long after")
	}
}

func TestAHoldDatedInTheFutureIsVoidNotKept(t *testing.T) { // clock skew must not extend a hold
	l := approved()
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	if !hold.Expired(l, now.Add(time.Minute), now) {
		t.Fatal("a hold made after now is kept")
	}
}

func TestACountBelowZeroIsRefusedNotAdmitted(t *testing.T) {
	if d := hold.Admit(approved(), hold.Counts{Tenant: -1, Principal: 0}); d.Admitted {
		t.Fatalf("a negative count admitted: %+v", d)
	}
}

func TestAnUnsetLimitNeverAdmits(t *testing.T) { // fail closed
	if d := hold.Admit(hold.Limits{}, hold.Counts{}); d.Admitted {
		t.Fatalf("zero limits admitted: %+v", d)
	}
}
