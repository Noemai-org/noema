package main

// A2239 (A2222, A2242; REQ-SEC-001, AGENT-16, AGENT-25, INV-12): the SYNTHETIC login service's identity holds only in the test and bench profiles. Outside them the core refuses to start when the identity
// provider's issuer is of the synthetic form (a host under the reserved ".invalid" top-level name, which can never resolve) or its directory is plain http on a loopback address (how the login service is
// served). The check is on the identity, not on a number: no threshold, TTL or bound is judged (AGENT-16). A real provider (a resolvable https issuer and an https directory) is unaffected in every profile.
// All values are SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// idpProfiled is the full synthetic provider environment under the profile given (unset when the profile is "-").
func idpProfiled(t *testing.T, profile string) envMap {
	t.Helper()
	e := idpEnvOf(t, idptest.New(t, "ES256"), "0s")
	if profile == "-" {
		delete(e, EnvProfile)
	} else {
		e[EnvProfile] = profile
	}
	return e
}

func TestTheSyntheticIdentityProviderStandsOnlyInTheTestAndBenchProfiles(t *testing.T) {
	for _, profile := range []string{"test", "bench"} {
		if a, err := buildIDP(osEnv(idpProfiled(t, profile)), clock.NewManual(epochIDP)); a == nil || err != nil {
			t.Errorf("profile %q: %v %v", profile, a, err)
		}
	}
	// every other profile, an unset one, an empty one and near misses (case, padding, a prefix, a list): the core does not start, and the error names the variable, never a value
	for _, profile := range []string{"-", "", "dev", "ci", "demo", "production", "prod", "Bench", "BENCH", "Test", " bench", "bench ", "bench,test", "bench1", "tests"} {
		e := idpProfiled(t, profile)
		a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP))
		if a != nil || err == nil {
			t.Errorf("profile %q: the synthetic provider was composed: %v %v", profile, a, err)
			continue
		}
		if !strings.Contains(err.Error(), EnvProfile) || strings.Contains(err.Error(), e[EnvIdpIssuer]) || strings.Contains(err.Error(), e[EnvIdpDirectoryURL]) {
			t.Errorf("profile %q: the error must name %s and echo no value: %v", profile, EnvProfile, err)
		}
	}
}

// Each mark of the synthetic login service refuses alone, so a real issuer cannot carry a synthetic directory, nor the reverse.
func TestEachMarkOfTheSyntheticLoginServiceRefusesAloneOutsideTheTestAndBenchProfiles(t *testing.T) {
	const realIssuer, realDirectory = "https://login.example.org/realm", "https://directory.example.org/dir"
	for _, profile := range []string{"-", "dev", "ci", "demo", "production"} {
		for name, edit := range map[string]func(envMap){
			"a synthetic issuer with an https directory": func(e envMap) {
				e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://idp.synthetic.invalid/bench", realDirectory
			},
			"an issuer that is the reserved name itself": func(e envMap) { e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://invalid/realm", realDirectory },
			"a synthetic issuer in upper case": func(e envMap) {
				e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://IDP.Synthetic.INVALID/realm", realDirectory
			},
			"a synthetic issuer with a dot at the end": func(e envMap) {
				e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://idp.synthetic.invalid./realm", realDirectory
			},
			"a synthetic issuer with a port": func(e envMap) {
				e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://idp.synthetic.invalid:8443/realm", realDirectory
			},
			"a real issuer with a directory on 127.0.0.1": func(e envMap) { e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = realIssuer, "http://127.0.0.1:8445/directory" },
			"a real issuer with a directory on localhost": func(e envMap) { e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = realIssuer, "http://localhost:8445/directory" },
			"a real issuer with a directory on ::1":       func(e envMap) { e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = realIssuer, "http://[::1]:8445/directory" },
			"a real issuer with a directory on 127.0.0.2": func(e envMap) { e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = realIssuer, "http://127.0.0.2/directory" },
		} {
			e := idpProfiled(t, profile)
			edit(e)
			if a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP)); a != nil || err == nil || !strings.Contains(err.Error(), EnvProfile) {
				t.Errorf("profile %q, %s: %v %v", profile, name, a, err)
			}
		}
	}
	// the same marks stand in the test and bench profiles
	for _, profile := range []string{"test", "bench"} {
		e := idpProfiled(t, profile)
		e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://idp.synthetic.invalid/bench", "http://127.0.0.1:8445/directory"
		if a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP)); a == nil || err != nil {
			t.Errorf("profile %q: %v %v", profile, a, err)
		}
	}
}

// A real provider is never refused for its profile: a resolvable https issuer and an https directory build in every profile, unset included, and an issuer that only looks like the reserved name does too.
func TestARealIdentityProviderIsNotRefusedForItsProfile(t *testing.T) {
	for _, profile := range []string{"-", "", "dev", "ci", "demo", "production", "test", "bench"} {
		for _, issuer := range []string{"https://login.example.org/realm", "https://invalid.example.org/realm", "https://notinvalid.example.org/x", "https://idp.invalid.example.org/x"} {
			e := idpProfiled(t, profile)
			e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = issuer, "https://directory.example.org/dir"
			if a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP)); a == nil || err != nil {
				t.Errorf("profile %q, issuer %q: %v %v", profile, issuer, a, err)
			}
		}
	}
}

// Only plain http on a loopback address is a mark: an https directory on one (a real provider behind a local proxy) is not.
func TestAnHttpsDirectoryOnALoopbackAddressIsNotAMark(t *testing.T) {
	e := idpProfiled(t, "production")
	e[EnvIdpIssuer], e[EnvIdpDirectoryURL] = "https://login.example.org/realm", "https://127.0.0.1:8445/directory"
	if a, err := buildIDP(osEnv(e), clock.NewManual(epochIDP)); a == nil || err != nil {
		t.Errorf("%v %v", a, err)
	}
}

// Every way the core composes the provider refuses: the session Authenticator of the edge and the real standing source use the same build.
func TestTheSyntheticProviderIsRefusedOnEveryPathOutsideTheTestAndBenchProfiles(t *testing.T) {
	e := idpProfiled(t, "production")
	if src, err := realStandingSource(osEnv(e), idpSusp{}); src != nil || err == nil {
		t.Errorf("the standing source: %v %v", src, err)
	}
	if a, err := idpOrNone(osEnv(e)); a != nil || err == nil {
		t.Errorf("the adapter: %v %v", a, err)
	}
}
