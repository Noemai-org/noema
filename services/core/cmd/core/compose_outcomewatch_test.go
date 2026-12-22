package main

// STM-01 (A1191; REQ-VER-004, REQ-VER-007, REQ-SEC-004; INV-29, AGENT-16; SYNTHETIC): the Outcome watch's four settings are required and have no default. A missing one is a named gap of /readyz
// ("outcome watch: NAME missing", fixed text, never a value); a present one that is not valid stops the process and the error names the setting and never echoes the value.

import (
	"strings"
	"testing"
	"time"
)

// the seven settings in order: the four of A1191 and the three values of A1323
func watchEnvFull() envMap {
	return envMap{EnvOutcomeDSNDir: "/run/outcome-dsn", EnvOutcomeKeyDir: "/run/outcome-keys", EnvOutcomeKeyMaxActive: "2", EnvOutcomeWatchSweepMS: "5000",
		EnvOutcomeWatchSweepTimeoutMS: "5000", EnvOutcomeWatchRollbackTimeoutMS: "30000", EnvOutcomeWatchPageLimit: "100"}
}

func TestTheOutcomeWatchSettingsAreNamedAsTheRulingNamesThem(t *testing.T) {
	for got, want := range map[string]string{EnvOutcomeDSNDir: "NOEMA_OUTCOME_DSN_DIR", EnvOutcomeKeyDir: "NOEMA_OUTCOME_KEY_DIR", EnvOutcomeKeyMaxActive: "NOEMA_OUTCOME_KEY_MAX_ACTIVE", EnvOutcomeWatchSweepMS: "NOEMA_OUTCOME_WATCH_SWEEP_MS"} {
		if got != want {
			t.Errorf("setting %q, want %q (A1191)", got, want)
		}
	}
}

func TestWithNoneOfTheOutcomeWatchSettingsEachIsNamedAndNothingIsInvented(t *testing.T) {
	set, missing, err := outcomeWatchSettingsFrom(Env{Getenv: envMap{}.get})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(missing, ",") != strings.Join(outcomeWatchNames, ",") {
		t.Fatalf("missing %v, want all seven in order", missing)
	}
	if set != (outcomeWatchSettings{}) {
		t.Fatalf("settings %+v, want the zero value: there is no default (AGENT-16)", set)
	}
	if _, m, err := outcomeWatchSettingsFrom(Env{}); err != nil || len(m) != 7 {
		t.Fatalf("no Getenv: %v %v", m, err)
	}
}

func TestEachOutcomeWatchSettingIsNamedWhileItIsTheOnlyOneMissing(t *testing.T) {
	full := watchEnvFull()
	for _, name := range outcomeWatchNames {
		e := envMap{}
		for k, v := range full {
			if k != name {
				e[k] = v
			}
		}
		_, missing, err := outcomeWatchSettingsFrom(Env{Getenv: e.get})
		if err != nil || len(missing) != 1 || missing[0] != name {
			t.Errorf("without %s: missing %v, err %v", name, missing, err)
		}
	}
}

func TestAllFourOutcomeWatchSettingsGiveTheSettingsAndNoGap(t *testing.T) {
	e := watchEnvFull()
	set, missing, err := outcomeWatchSettingsFrom(Env{Getenv: e.get})
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing %v, err %v", missing, err)
	}
	if set.DSNDir != "/run/outcome-dsn" || set.KeyDir != "/run/outcome-keys" || set.KeyMaxActive != 2 || set.SweepEvery != 5*time.Second || set.SweepTimeout != 5*time.Second || set.Rollback != 30*time.Second || set.PageLimit != 100 {
		t.Fatalf("settings %+v", set)
	}
}

func TestAnInvalidOutcomeWatchSettingStopsTheProcessAndTheErrorNeverEchoesTheValue(t *testing.T) {
	base := func() envMap {
		return watchEnvFull()
	}
	for _, c := range []struct{ name, value string }{
		{EnvOutcomeKeyMaxActive, "0"}, {EnvOutcomeKeyMaxActive, "1000"}, {EnvOutcomeKeyMaxActive, "abc"}, {EnvOutcomeKeyMaxActive, "-1"},
		{EnvOutcomeWatchSweepMS, "0"}, {EnvOutcomeWatchSweepMS, "-5"}, {EnvOutcomeWatchSweepMS, "1.5"}, {EnvOutcomeWatchSweepMS, "x9secret"}, {EnvOutcomeWatchSweepMS, "007"},
		{EnvOutcomeWatchSweepTimeoutMS, "0"}, {EnvOutcomeWatchSweepTimeoutMS, "x9secret"}, {EnvOutcomeWatchRollbackTimeoutMS, "-5"}, {EnvOutcomeWatchRollbackTimeoutMS, "1.5"},
		{EnvOutcomeWatchPageLimit, "0"}, {EnvOutcomeWatchPageLimit, "x9secret"}, {EnvOutcomeWatchPageLimit, "-1"},
	} {
		e := base()
		e[c.name] = c.value
		_, _, err := outcomeWatchSettingsFrom(Env{Getenv: e.get})
		if err == nil || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s=%q: err %v, want an error naming the setting", c.name, c.value, err)
			continue
		}
		if strings.Contains(err.Error(), c.value) && c.value != "0" && c.value != "1000" {
			t.Errorf("%s=%q: the error echoes the value: %v", c.name, c.value, err)
		}
	}
}

func TestReadinessNamesTheOutcomeWatchAndEachSettingItLacks(t *testing.T) {
	c := full()
	c.OutcomeWatch = nil
	c.OutcomeWatchUnbuilt = []string{EnvOutcomeDSNDir, EnvOutcomeWatchSweepMS}
	names := missing(c, okAPI)
	want := []string{"outcome watch", "outcome watch: " + EnvOutcomeDSNDir + " missing", "outcome watch: " + EnvOutcomeWatchSweepMS + " missing"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("missing %v, want %v", names, want)
	}
	if got := notConfigured(names); strings.Contains(got, "/run/") {
		t.Fatalf("the readiness line carries a value: %q", got)
	}
}

func TestACompleteCompositionIncludesTheOutcomeWatch(t *testing.T) {
	if full().OutcomeWatch == nil {
		t.Fatal("full() has no outcome watch: the slice is not complete without it (A1191)")
	}
	if names := missing(full(), okAPI); len(names) != 0 {
		t.Fatalf("a complete composition is missing %v", names)
	}
}
