package lapse_test

// AMB-05 (REQ-AMB-006, US-11; INV-30, AGENT-16): the clarification options expire after the options' life (CLARIFICATION_EXPIRED, no state change), an investigation with no activity goes
// DORMANT after the inactivity time, and a dormant one is EXPIRED when the time without a resume has passed. A lapse is due AT its duration, never before, and only in the states the
// rule is about. The durations are configuration with no default. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
)

const (
	optionsTTL = 10 * time.Minute
	dormant    = 30 * time.Minute
	expire     = 72 * time.Hour
)

var t0 = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

func cfg(t *testing.T) lapse.Config {
	t.Helper()
	c, err := lapse.New(optionsTTL, dormant, expire)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func waiting() lapse.Investigation {
	return lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0}
}

func TestTheOptionsExpireAtTheirLifeAndNotBefore(t *testing.T) {
	c := cfg(t)
	for _, tc := range []struct {
		after time.Duration
		want  lapse.Action
	}{{optionsTTL - time.Nanosecond, lapse.None}, {optionsTTL, lapse.ExpireOptions}, {optionsTTL + time.Second, lapse.ExpireOptions}} {
		got, err := c.Next(waiting(), t0.Add(tc.after))
		if err != nil || got != tc.want {
			t.Errorf("after %v: %q, %v; want %q", tc.after, got, err, tc.want)
		}
	}
}

func TestExpiredOptionsAreNotExpiredTwice(t *testing.T) {
	in := waiting()
	in.OptionsExpired = true
	got, err := cfg(t).Next(in, t0.Add(dormant-time.Nanosecond))
	if err != nil || got != lapse.None {
		t.Fatalf("%q, %v; want nothing: CLARIFICATION_EXPIRED is already recorded", got, err)
	}
}

func TestAnInvestigationWithNoActivityGoesDormantAtTheInactivityTimeAndNotBefore(t *testing.T) {
	in := waiting()
	in.OptionsExpired = true
	for _, tc := range []struct {
		after time.Duration
		want  lapse.Action
	}{{dormant - time.Nanosecond, lapse.None}, {dormant, lapse.GoDormant}, {dormant + time.Hour, lapse.GoDormant}} {
		got, err := cfg(t).Next(in, t0.Add(tc.after))
		if err != nil || got != tc.want {
			t.Errorf("after %v: %q, %v; want %q", tc.after, got, err, tc.want)
		}
	}
}

func TestTheOptionsExpireBeforeTheInvestigationGoesDormant(t *testing.T) {
	got, err := cfg(t).Next(waiting(), t0.Add(dormant+time.Hour))
	if err != nil || got != lapse.ExpireOptions {
		t.Fatalf("%q, %v; want the options' expiry recorded first", got, err)
	}
}

func TestActivityRestartsTheInactivityClock(t *testing.T) {
	in := waiting()
	in.OptionsExpired = true
	in.LastActivity = t0.Add(20 * time.Minute)
	if got, err := cfg(t).Next(in, t0.Add(dormant)); err != nil || got != lapse.None {
		t.Fatalf("%q, %v; want nothing: the last activity was 20 minutes later", got, err)
	}
}

func TestADormantInvestigationExpiresAtTheTimeWithoutAResumeAndNotBefore(t *testing.T) {
	in := lapse.Investigation{State: "DORMANT", LastActivity: t0}
	for _, tc := range []struct {
		after time.Duration
		want  lapse.Action
	}{{expire - time.Nanosecond, lapse.None}, {expire, lapse.ExpireDormant}, {expire + time.Hour, lapse.ExpireDormant}} {
		got, err := cfg(t).Next(in, t0.Add(tc.after))
		if err != nil || got != tc.want {
			t.Errorf("after %v: %q, %v; want %q", tc.after, got, err, tc.want)
		}
	}
}

func TestNoOtherStateEverLapses(t *testing.T) {
	table, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range table.States() {
		if s == "AWAITING_CLARIFICATION" || s == "DORMANT" {
			continue
		}
		in := lapse.Investigation{State: s, LastActivity: t0, OptionsIssued: t0}
		if got, err := cfg(t).Next(in, t0.Add(expire*10)); err != nil || got != lapse.None {
			t.Errorf("%s: %q, %v; want nothing", s, got, err)
		}
	}
}

func TestEveryActionIsAnArrowOfTheTransitionTable(t *testing.T) {
	table, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	if !table.Allowed("AWAITING_CLARIFICATION", "DORMANT") || !table.Allowed("DORMANT", "EXPIRED") {
		t.Fatal("the table has no arrow for a lapse")
	}
	if len(table.Exits("EXPIRED")) != 0 {
		t.Errorf("EXPIRED has exits %v; it is terminal", table.Exits("EXPIRED"))
	}
}

func TestDurationsThatAreNotPositiveAndOrderedAreRefused(t *testing.T) {
	for name, d := range map[string][3]time.Duration{
		"zero options":          {0, dormant, expire},
		"negative dormant":      {optionsTTL, -time.Minute, expire},
		"zero expire":           {optionsTTL, dormant, 0},
		"options after dormant": {dormant + time.Second, dormant, expire},
		"dormant after expire":  {optionsTTL, expire, dormant},
		"dormant equals expire": {optionsTTL, dormant, dormant},
	} {
		if _, err := lapse.New(d[0], d[1], d[2]); !errors.Is(err, lapse.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
}

func TestFactsThatCannotBeJudgedAreAnErrorAndNeverALapse(t *testing.T) {
	c := cfg(t)
	for name, tc := range map[string]struct {
		in  lapse.Investigation
		now time.Time
	}{
		"no activity time":       {lapse.Investigation{State: "AWAITING_CLARIFICATION", OptionsIssued: t0}, t0.Add(expire)},
		"activity in the future": {lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0.Add(time.Hour), OptionsIssued: t0}, t0},
		"dormant with no time":   {lapse.Investigation{State: "DORMANT"}, t0.Add(expire)},
		"options in the future":  {lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0.Add(time.Hour)}, t0},
	} {
		if got, err := c.Next(tc.in, tc.now); !errors.Is(err, lapse.ErrFacts) || got != lapse.None {
			t.Errorf("%s: %q, %v; want ErrFacts and no action", name, got, err)
		}
	}
}

func TestTheOptionsLifeRunsFromTheirIssueAndNotFromTheLastActivity(t *testing.T) {
	in := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsIssued: t0.Add(5 * time.Minute)}
	c := cfg(t)
	if got, err := c.Next(in, t0.Add(optionsTTL)); err != nil || got != lapse.None {
		t.Errorf("at the activity's 10 minutes: %q, %v; want nothing, the options are 5 minutes old", got, err)
	}
	if got, err := c.Next(in, t0.Add(5*time.Minute+optionsTTL)); err != nil || got != lapse.ExpireOptions {
		t.Errorf("at the options' 10 minutes: %q, %v; want ExpireOptions", got, err)
	}
}

// A798 (the Architect, 29 Nov 2026; interim, relayed): zero options issued must not error. An investigation that waits with no clarification options open (the question is not an option
// list, or none was issued) has no options to expire, and dormancy still evaluates from the last activity.
func TestAWaitingInvestigationWithNoOptionsIssuedGoesDormantFromItsLastActivity(t *testing.T) {
	in := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0}
	c := cfg(t)
	for _, tc := range []struct {
		after time.Duration
		want  lapse.Action
	}{{optionsTTL, lapse.None}, {dormant - time.Nanosecond, lapse.None}, {dormant, lapse.GoDormant}, {dormant + time.Hour, lapse.GoDormant}} {
		got, err := c.Next(in, t0.Add(tc.after))
		if err != nil || got != tc.want {
			t.Errorf("after %v: %q, %v; want %q and no error", tc.after, got, err, tc.want)
		}
	}
}

func TestNoOptionsIssuedMeansNoOptionsToExpireWhateverTheExpiredFlagSays(t *testing.T) {
	for _, expired := range []bool{false, true} {
		in := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsExpired: expired}
		if got, err := cfg(t).Next(in, t0.Add(dormant-time.Second)); err != nil || got == lapse.ExpireOptions {
			t.Errorf("expired=%v: %q, %v; want nothing to expire", expired, got, err)
		}
	}
}

func TestADormancyStillNeedsALastActivityNotAfterNow(t *testing.T) {
	c := cfg(t)
	for name, in := range map[string]lapse.Investigation{
		"no activity time, no options": {State: "AWAITING_CLARIFICATION"},
		"activity in the future":       {State: "AWAITING_CLARIFICATION", LastActivity: t0.Add(time.Hour)},
	} {
		if got, err := c.Next(in, t0); !errors.Is(err, lapse.ErrFacts) || got != lapse.None {
			t.Errorf("%s: %q, %v; want ErrFacts and no action", name, got, err)
		}
	}
}

// Codex on #1091 (P2): the expired-and-cleared path. After CLARIFICATION_EXPIRED is recorded and the options are cleared, `OptionsIssued` is zero and `OptionsExpired` is true; dormancy
// must still evaluate from the last activity (REQ-AMB-006, A798).
func TestDormancyEvaluatesAfterTheOptionsExpiredAndWereCleared(t *testing.T) {
	in := lapse.Investigation{State: "AWAITING_CLARIFICATION", LastActivity: t0, OptionsExpired: true}
	c := cfg(t)
	for _, tc := range []struct {
		after time.Duration
		want  lapse.Action
	}{{dormant - time.Nanosecond, lapse.None}, {dormant, lapse.GoDormant}} {
		if got, err := c.Next(in, t0.Add(tc.after)); err != nil || got != tc.want {
			t.Errorf("after %v: %q, %v; want %q and no error", tc.after, got, err, tc.want)
		}
	}
}
