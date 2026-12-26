package main

import (
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// TRU-22 (A2236; INV-12, AGENT-16): the ops process refuses the benchmark's operator settings unless NOEMA_PROFILE names the benchmark's own profile. SYNTHETIC.
func TestTheOpsProcessRefusesTheBenchmarksLoginSettingsOutsideItsProfiles(t *testing.T) {
	built := func(profile string) error {
		e := modeEnv(t)
		e[EnvOperatorMaxLifetimeSeconds], e[EnvOperatorSkewSeconds], e[EnvOperatorStepUpMaxAgeSeconds] = "300", "60", "300"
		e[EnvOperatorStepUpAllowedAMR], e[EnvOperatorStepUpPossessionAMR], e[EnvProfile] = "synthetic", "synthetic", profile
		env := Env{Getenv: e.get, ReadDir: os.ReadDir, ReadFile: os.ReadFile}
		s, err := loadModeSettings(env)
		if err != nil {
			t.Fatal(err)
		}
		_, err = operatorVerifier(env, clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)), s)
		return err
	}
	for _, p := range []string{"", "dev", "ci", "demo", "prod", "Bench", "bench "} {
		if built(p) == nil {
			t.Errorf("profile %q: built", p)
		}
	}
	for _, p := range []string{"bench", "test"} {
		if err := built(p); err != nil {
			t.Errorf("profile %q: %v", p, err)
		}
	}
}
