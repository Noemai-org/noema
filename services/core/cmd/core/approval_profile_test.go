package main

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// A2274 (US-18, TRU-07; REQ-TRU-009; INV-25, AGENT-16): the benchmark's approval life and leeway are SYNTHETIC and for the synthetic stacks alone. A core that is not started in one refuses to start with them, near misses of the profile's name included.
func TestADeploymentRefusesTheBenchmarksApprovalValues(t *testing.T) {
	built := func(profile, life, skew string) error {
		ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{"NOEMA_PROFILE": profile, EnvApprovalMaxLifetimeMS: life, EnvApprovalSkewMS: skew}), clock.NewManual(apiEpoch), aaPack("syn"), nil)
		if (err == nil) != (ev != nil) {
			t.Fatalf("profile %q: a gate %v with the error %v", profile, ev, err)
		}
		return err
	}
	for _, profile := range []string{"<unset>", "", "dev", "ci", "demo", "prod", "production", "Bench", "BENCH", " bench", "bench ", "bench\n", "benches", "test,bench"} {
		if err := built(profile, "300000", "60000"); err == nil || !strings.Contains(err.Error(), EnvApprovalMaxLifetimeMS) || !strings.Contains(err.Error(), EnvApprovalSkewMS) || strings.Contains(err.Error(), "300000") {
			t.Errorf("profile %q: %v; want a refusal that names both settings and no value", profile, err)
		}
		for _, own := range [][2]string{{"300000", "30000"}, {"600000", "60000"}} { // either alone may be what the Founders choose for a real tenant: the pair is the benchmark's
			if err := built(profile, own[0], own[1]); err != nil {
				t.Errorf("profile %q with a deployment's own %v: %v", profile, own, err)
			}
		}
	}
	for _, profile := range []string{"bench", "test"} {
		if err := built(profile, "300000", "60000"); err != nil {
			t.Errorf("profile %q: %v", profile, err)
		}
	}
}
