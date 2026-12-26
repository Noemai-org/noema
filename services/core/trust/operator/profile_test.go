package operator_test

// TRU-22 (A2236; REQ-TRU-017, REQ-SEC-001; INV-12, AGENT-16): the benchmark's operator logs in by a factor that no person has, under values the Founder approved for the synthetic stacks only (OD-P-321).
// A process that was not started in the bench or the test profile refuses both. SYNTHETIC.

import (
	"crypto/ecdsa"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// deployable is every profile that is not the benchmark's own, with near misses: none of them is ever read as bench.
var deployable = []string{"", "dev", "ci", "demo", "prod", "production", "Bench", "BENCH", " bench", "bench ", "bench\n", "benchmark", "test,bench"}

func profileConfig(key *ecdsa.PrivateKey, profile string, p operator.Policy) operator.Config {
	return operator.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Policy: p, Profile: profile, Clock: clock.NewManual(epoch)}
}

func TestADeploymentRefusesAPolicyThatNamesTheSyntheticFactor(t *testing.T) {
	key := newKey(t)
	for name, p := range map[string]operator.Policy{
		"alone":              {MaxAge: time.Minute, AllowedAMR: []string{"synthetic"}, PossessionAMR: []string{"synthetic"}},
		"beside real ones":   {MaxAge: time.Minute, AllowedAMR: []string{"pwd", "hwk", "synthetic"}, PossessionAMR: []string{"hwk"}},
		"as the possession":  {MaxAge: time.Minute, AllowedAMR: []string{"hwk", "synthetic"}, PossessionAMR: []string{"hwk", "synthetic"}},
		"as a second factor": {MaxAge: time.Hour, AllowedAMR: []string{"synthetic", "hwk"}, PossessionAMR: []string{"hwk"}},
	} {
		for _, profile := range deployable {
			if _, err := operator.NewVerifier(profileConfig(key, profile, p)); err == nil {
				t.Errorf("%s, profile %q: built", name, profile)
			}
		}
		for _, profile := range []string{"bench", "test"} {
			if _, err := operator.NewVerifier(profileConfig(key, profile, p)); err != nil {
				t.Errorf("%s, profile %q: %v", name, profile, err)
			}
		}
	}
}

func TestADeploymentRefusesTheBenchmarksValuesEvenWithARealFactor(t *testing.T) {
	key := newKey(t)
	bench := func(profile string) operator.Config {
		c := profileConfig(key, profile, operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}})
		c.MaxLifetime, c.Skew = 5*time.Minute, time.Minute
		return c
	}
	for _, profile := range deployable {
		if _, err := operator.NewVerifier(bench(profile)); err == nil {
			t.Errorf("profile %q: built with the benchmark's three values", profile)
		}
	}
	for _, profile := range []string{"bench", "test"} {
		if _, err := operator.NewVerifier(bench(profile)); err != nil {
			t.Errorf("profile %q: %v", profile, err)
		}
	}
	for name, f := range map[string]func(*operator.Config){ // a deployment's own values are the Founders' to choose: only the benchmark's set, as a whole, is refused
		"another age":      func(c *operator.Config) { c.Policy.MaxAge = 4 * time.Minute },
		"another lifetime": func(c *operator.Config) { c.MaxLifetime = 10 * time.Minute },
		"another leeway":   func(c *operator.Config) { c.Skew = 30 * time.Second },
	} {
		c := bench("")
		f(&c)
		if _, err := operator.NewVerifier(c); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestADeploymentAcceptsNoTokenOfASyntheticLogin(t *testing.T) { // not even for a lowering, which needs no step-up
	key := newKey(t)
	for _, amr := range [][]string{{"synthetic"}, {"hwk", "synthetic"}, {"synthetic", "pwd", "hwk"}} {
		c := goodClaims(t)
		c["amr"] = amr
		tok := mint(t, key, goodHeader(), c)
		for _, profile := range deployable {
			v, err := operator.NewVerifier(profileConfig(key, profile, policy))
			if err != nil {
				t.Fatal(err)
			}
			if got, err := v.Verify(tok, tenant, request()); !errors.Is(err, operator.ErrInvalid) || got.Operator.PrincipalID != "" {
				t.Errorf("%v, profile %q: %+v %v", amr, profile, got, err)
			}
			if _, err := v.VerifyOpen(tok, tenant, "hof_SYNTH0001"); !errors.Is(err, operator.ErrInvalid) {
				t.Errorf("%v, profile %q, opening a handoff: %v", amr, profile, err)
			}
		}
	}
	c := goodClaims(t)
	c["amr"] = []string{"synthetic"}
	v, err := operator.NewVerifier(profileConfig(key, "bench", operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"synthetic"}, PossessionAMR: []string{"synthetic"}}))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v.Verify(mint(t, key, goodHeader(), c), tenant, request()); err != nil || got.Operator.Assurance != modes.AssuranceStepUp {
		t.Errorf("the benchmark's own login in its own profile: %+v %v", got, err)
	}
}
