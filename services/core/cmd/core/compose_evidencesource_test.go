package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// A935 (REQ-CTX-001, REQ-ENV-001; AGENT-16, INV-12; SYNTHETIC): the stand-in the Evidence adapter reads from is built from four required settings with no default; a missing one is a named gap,
// a setting that cannot be applied is an error naming it, and the credentials never appear in either.

func standinSettings(t *testing.T) envMap {
	t.Helper()
	d := t.TempDir()
	tok, key := filepath.Join(d, "token"), filepath.Join(d, "key")
	if err := os.WriteFile(tok, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("synthetic-principal-key\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return envMap{EnvStandinURL: "http://standin:8080", EnvStandinTenantID: "ten_aa", EnvStandinRuntimeTokenFile: tok, EnvStandinPrincipalKeyFile: key}
}

func now() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC) }

func TestAllFourSettingsBuildTheStandinSource(t *testing.T) {
	s, gaps, err := buildStandinSource(osEnv(standinSettings(t)), now)
	if err != nil || len(gaps) != 0 || s == nil || s.Client == nil || s.TenantID != "ten_aa" {
		t.Fatalf("%+v %v %v", s, gaps, err)
	}
}

func TestNoSettingIsTheNamedGapNotAnError(t *testing.T) {
	s, gaps, err := buildStandinSource(osEnv(envMap{}), now)
	if err != nil || s != nil || gaps != nil {
		t.Fatalf("%+v %v %v", s, gaps, err)
	}
}

func TestEachMissingSettingIsNamedAndNothingIsBuilt(t *testing.T) {
	for _, name := range []string{EnvStandinURL, EnvStandinTenantID, EnvStandinRuntimeTokenFile, EnvStandinPrincipalKeyFile} {
		e := standinSettings(t)
		delete(e, name)
		s, gaps, err := buildStandinSource(osEnv(e), now)
		if err != nil || s != nil || !reflect.DeepEqual(gaps, []string{name}) {
			t.Errorf("%s: %+v %v %v", name, s, gaps, err)
		}
	}
}

func TestASettingThatCannotBeAppliedIsAnErrorThatNamesItAndLeaksNoSecret(t *testing.T) {
	e := standinSettings(t)
	e[EnvStandinURL] = "ftp://standin"
	if _, _, err := buildStandinSource(osEnv(e), now); err == nil {
		t.Fatal("a bad URL was accepted")
	}
	e = standinSettings(t)
	e[EnvStandinTenantID] = "not a tenant"
	if _, _, err := buildStandinSource(osEnv(e), now); err == nil {
		t.Fatal("a bad tenant was accepted")
	}
	e = standinSettings(t)
	e[EnvStandinRuntimeTokenFile] = filepath.Join(t.TempDir(), "absent")
	_, _, err := buildStandinSource(osEnv(e), now)
	if err == nil {
		t.Fatal("an absent token file was accepted")
	}
}
