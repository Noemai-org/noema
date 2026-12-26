package main

import (
	"testing"
)

// TRU-22 (A2236; INV-12, AGENT-16): the benchmark's settings start the provisioning command in the bench and the test profile and in no other. With no profile the process is a deployment. SYNTHETIC.
func TestTheBenchmarksLoginSettingsAreRefusedOutsideItsProfiles(t *testing.T) {
	bench := goodArgs()
	for flag, v := range map[string]string{"--operator-max-lifetime-seconds": "300", "--operator-skew-seconds": "60", "--operator-stepup-max-age-seconds": "300", "--operator-stepup-allowed-amr": "synthetic", "--operator-stepup-possession-amr": "synthetic"} {
		bench = with(bench, flag, v)
	}
	w := newWorld(t, true)
	built := func(args []string) error {
		s, ok := parseArgs(args)
		if !ok {
			t.Fatal("the arguments are refused")
		}
		s.identity.keyDir = w.idp.dir
		_, err := newVerifier(s.identity, w.store.Clock)
		return err
	}
	if built(bench) == nil {
		t.Error("no profile: built")
	}
	for _, p := range []string{"dev", "ci", "demo", "prod"} {
		if built(with(bench, "--profile", p)) == nil {
			t.Errorf("profile %s: built", p)
		}
	}
	for _, p := range []string{"bench", "test"} {
		if err := built(with(bench, "--profile", p)); err != nil {
			t.Errorf("profile %s: %v", p, err)
		}
	}
	for _, p := range []string{"", "Bench", "bench ", "bench,test"} {
		if _, ok := parseArgs(with(bench, "--profile", p)); ok {
			t.Errorf("profile %q: accepted", p)
		}
	}
	if _, ok := parseArgs(append(with(bench, "--profile", "demo"), "--profile", "bench")); ok {
		t.Error("a second profile was accepted")
	}
}
