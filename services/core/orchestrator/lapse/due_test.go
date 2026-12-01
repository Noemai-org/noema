package lapse_test

// AMB-05 (REQ-AMB-006; INV-30, AGENT-16): the time of the NEXT lapse, which a durable timer sleeps until. It is the instant at which Next would first answer something other than
// None, so the two never disagree: a timer that wakes at NextDue finds Next ready, and one that wakes a nanosecond earlier finds none. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
)

func TestTheNextDueTimeIsTheEarliestLapseOfAWaitingInvestigation(t *testing.T) {
	c := cfg(t)
	in := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0.Add(time.Minute)}
	at, act, err := c.NextDue(in)
	if err != nil || act != lapse.ExpireOptions || !at.Equal(t0.Add(time.Minute+optionsTTL)) {
		t.Fatalf("%v, %q, %v; want the options' end at %v", at, act, err, t0.Add(time.Minute+optionsTTL))
	}
	in.OptionsExpired = true
	at, act, err = c.NextDue(in)
	if err != nil || act != lapse.GoDormant || !at.Equal(t0.Add(dormant)) {
		t.Fatalf("%v, %q, %v; want dormancy at %v", at, act, err, t0.Add(dormant))
	}
}

func TestADormantInvestigationExpiresTheExpiryTimeAfterItsLastActivity(t *testing.T) {
	at, act, err := cfg(t).NextDue(lapse.Investigation{State: "DORMANT", LastActivity: t0})
	if err != nil || act != lapse.ExpireDormant || !at.Equal(t0.Add(expire)) {
		t.Fatalf("%v, %q, %v; want the expiry at %v (the 72 hours start at the last activity, A790)", at, act, err, t0.Add(expire))
	}
}

func TestAStateThatNeverLapsesHasNoDueTime(t *testing.T) {
	for _, s := range []string{"EVALUATING", "EXPIRED", "PLANNED", "RECEIVED"} {
		at, act, err := cfg(t).NextDue(lapse.Investigation{State: orchestrator.State(s), LastActivity: t0})
		if err != nil || act != lapse.None || !at.IsZero() {
			t.Errorf("%s: %v, %q, %v; want no due time", s, at, act, err)
		}
	}
}

func TestFactsThatCannotBeJudgedHaveNoDueTime(t *testing.T) {
	for name, in := range map[string]lapse.Investigation{
		"waiting with no activity time": {State: "AWAITING_CLARIFICATION", OptionsIssued: t0},
		"waiting with no options":       {State: "AWAITING_CLARIFICATION", LastActivity: t0},
		"dormant with no activity time": {State: "DORMANT"},
	} {
		if at, act, err := cfg(t).NextDue(in); !errors.Is(err, lapse.ErrFacts) || act != lapse.None || !at.IsZero() {
			t.Errorf("%s: %v, %q, %v; want ErrFacts and nothing", name, at, act, err)
		}
	}
}

// The agreement property: Next at the due time answers the due action, one nanosecond earlier it answers None.
func TestNextAgreesWithTheDueTimeAtItsBoundary(t *testing.T) {
	c := cfg(t)
	for _, in := range []lapse.Investigation{
		{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0},
		{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0, OptionsExpired: true},
		{State: "DORMANT", LastActivity: t0},
	} {
		at, act, err := c.NextDue(in)
		if err != nil || act == lapse.None {
			t.Fatalf("%+v: %v, %q, %v", in, at, act, err)
		}
		if got, err := c.Next(in, at); err != nil || got != act {
			t.Errorf("%+v: Next at the due time = %q, %v; want %q", in, got, err, act)
		}
		if got, err := c.Next(in, at.Add(-time.Nanosecond)); err != nil || got != lapse.None {
			t.Errorf("%+v: Next a nanosecond before = %q, %v; want none", in, got, err)
		}
	}
}

// A806, A798 (Codex P2 on noema#1099): a waiting investigation with no options open (OptionsIssued zero, whatever the expired flag says) has nothing to expire, so its next lapse is
// dormancy from its last activity, and NextDue agrees with Next on that. Facts that cannot be judged (no last activity) stay ErrFacts (INV-16). All data is SYNTHETIC.
func TestAWaitingInvestigationWithNoOptionsOpenIsDueDormantFromItsLastActivity(t *testing.T) {
	c := cfg(t)
	for name, in := range map[string]lapse.Investigation{
		"options expired, none open": {State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsExpired: true},
		"no options ever issued":     {State: "AWAITING_CLARIFICATION", LastActivity: t0},
	} {
		at, act, err := c.NextDue(in)
		if err != nil || act != lapse.GoDormant || !at.Equal(t0.Add(dormant)) {
			t.Errorf("%s: %v, %q, %v; want dormancy at %v from the last activity", name, at, act, err, t0.Add(dormant))
			continue
		}
		if got, err := c.Next(in, at); err != nil || got != lapse.GoDormant {
			t.Errorf("%s: Next at the due time = %q, %v; want GO_DORMANT", name, got, err)
		}
		if got, err := c.Next(in, at.Add(-time.Nanosecond)); err != nil || got != lapse.None {
			t.Errorf("%s: Next a nanosecond before = %q, %v; want none", name, got, err)
		}
	}
}

func TestAWaitingInvestigationWithNoOptionsOpenAndNoLastActivityIsStillAnErrorOfFacts(t *testing.T) {
	for name, in := range map[string]lapse.Investigation{
		"expired, no activity": {State: "AWAITING_CLARIFICATION", OptionsExpired: true},
		"nothing at all":       {State: "AWAITING_CLARIFICATION"},
	} {
		if at, act, err := cfg(t).NextDue(in); !errors.Is(err, lapse.ErrFacts) || act != lapse.None || !at.IsZero() {
			t.Errorf("%s: %v, %q, %v; want ErrFacts and nothing", name, at, act, err)
		}
	}
}
