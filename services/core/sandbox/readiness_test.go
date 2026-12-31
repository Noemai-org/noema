package sandbox

import (
	"errors"
	"testing"
	"time"
)

// SBX-03 (design v3.2 section 10, REQ-SBX-003). The readiness test is dated, expiring, bound to one deployment and its configuration; only a run by Decurrent counts.
var t0 = time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)

func goodRun() ReadinessRun {
	return ReadinessRun{DeploymentID: "dep_a", ConfigHash: "cfg1", RunBy: RunByDecurrent, Read: StatusPassed, Ask: StatusPassed, Act: StatusPassed, Unknown: StatusPassed}
}

func TestADecurrentRunWithFourPassesIssuesADatedExpiringAttestation(t *testing.T) {
	a, err := Issue(goodRun(), t0, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !a.IssuedAt.Equal(t0) || !a.ExpiresAt.Equal(t0.Add(24*time.Hour)) || a.DeploymentID != "dep_a" || a.ConfigHash != "cfg1" {
		t.Fatalf("%+v", a)
	}
	if a.SufficientToActAlone() {
		t.Fatal("readiness is required for acting alone and never enough")
	}
}

func TestADevelopersOwnRunIsARehearsalAndIssuesNothing(t *testing.T) {
	r := goodRun()
	r.RunBy = RunByDeveloper
	if _, err := Issue(r, t0, time.Hour); !errors.Is(err, ErrRehearsal) {
		t.Fatalf("want ErrRehearsal, got %v", err)
	}
}

func TestAnythingShortOfFourPassesIssuesNothing(t *testing.T) {
	for _, s := range []Status{StatusFailed, StatusBlocked, StatusNotRun, StatusNotApplicable} {
		for field := 0; field < 4; field++ {
			r := goodRun()
			switch field {
			case 0:
				r.Read = s
			case 1:
				r.Ask = s
			case 2:
				r.Act = s
			case 3:
				r.Unknown = s
			}
			if _, err := Issue(r, t0, time.Hour); !errors.Is(err, ErrNotAllPassed) {
				t.Errorf("%s in part %d: want ErrNotAllPassed, got %v", s, field, err)
			}
		}
	}
}

func TestTheLifetimeIsAFounderValueWithNoDefault(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Hour} {
		if _, err := Issue(goodRun(), t0, d); !errors.Is(err, ErrNoLifetime) {
			t.Fatalf("%v: want ErrNoLifetime, got %v", d, err)
		}
	}
}

func TestAnAttestationHoldsOnlyForItsDeploymentItsConfigurationAndItsWindow(t *testing.T) {
	a, _ := Issue(goodRun(), t0, time.Hour)
	cases := []struct {
		name string
		dep  string
		cfg  string
		now  time.Time
		want bool
	}{
		{"exact", "dep_a", "cfg1", t0.Add(time.Minute), true},
		{"another deployment", "dep_b", "cfg1", t0.Add(time.Minute), false},
		{"the configuration changed", "dep_a", "cfg2", t0.Add(time.Minute), false},
		{"at the instant of expiry", "dep_a", "cfg1", t0.Add(time.Hour), false},
		{"after expiry", "dep_a", "cfg1", t0.Add(2 * time.Hour), false},
		{"before issue (clock skew)", "dep_a", "cfg1", t0.Add(-time.Second), false},
	}
	for _, c := range cases {
		if got := a.Valid(c.dep, c.cfg, c.now); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
