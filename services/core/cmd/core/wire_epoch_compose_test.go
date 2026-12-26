package main

// wire_epoch_compose_test.go proves that Compose gives the Interpreter its epoch setup from settings that already exist (A1259; UND-04; REQ-INT-001; INV-19, INV-12): the case read
// token's client, NOEMA_EVIDENCE_RESOURCE_KIND and NOEMA_READ_TIMEOUT_MS. A part that is not given is a named gap (the Interpreter is not built), never a default. SYNTHETIC token, nothing dialled.

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
)

// epochSettings are the settings of the epoch setup, complete.
func epochSettings(t *testing.T) envMap {
	t.Helper()
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte("synthetic-case-read-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return envMap{EnvEvidenceResourceKind: "x.transaction", EnvEvidenceSourceCase: "x.src.desk", EnvEvidenceCaseKind: "x.job", standinsource.EnvListURL: "http://127.0.0.1:1", standinsource.EnvListTokenFile: tok, EnvReadTimeoutMS: "2000"}
}

func TestACompleteEpochSettingsGiveTheSetupTheKindAndTheReadBound(t *testing.T) {
	setup, gap, err := epochSetupFrom(Env{Getenv: epochSettings(t).get})
	if err != nil || len(gap) != 0 || setup == nil {
		t.Fatalf("setup %v, gap %v, err %v; want a setup", setup, gap, err)
	}
	if setup.Kind != "x.transaction" || setup.Timeout != 2*time.Second || setup.Cases == nil {
		t.Errorf("setup %+v; want the kind of the setting, 2 s and a case-list reader", setup)
	}
}

func TestAMissingEpochSettingIsANamedGapAndNeverADefault(t *testing.T) {
	for _, name := range []string{EnvEvidenceResourceKind, EnvReadTimeoutMS, standinsource.EnvListURL, standinsource.EnvListTokenFile} {
		e := epochSettings(t)
		delete(e, name)
		setup, gap, err := epochSetupFrom(Env{Getenv: e.get})
		if err != nil || setup != nil || !slices.Contains(gap, name) {
			t.Errorf("without %s: setup %v, gap %v, err %v; want no setup and the setting named", name, setup, gap, err)
		}
	}
	if setup, gap, _ := epochSetupFrom(Env{Getenv: envMap{}.get}); setup != nil || len(gap) != 6 {
		t.Errorf("no setting: setup %v, gap %v; want no setup and the six settings named", setup, gap)
	}
}

func TestAnInvalidReadBoundStopsTheEpochSetup(t *testing.T) {
	e := epochSettings(t)
	e[EnvReadTimeoutMS] = "soon"
	if setup, _, err := epochSetupFrom(Env{Getenv: e.get}); err == nil || setup != nil {
		t.Errorf("setup %v, err %v; want an error", setup, err)
	}
}

// With every Understanding setting and no epoch setting there is no Interpreter: the gap names the epoch settings (A1259, A486).
func TestComposeNamesTheEpochGapAndBuildsNoInterpreterWithoutTheEpochSettings(t *testing.T) {
	e := ucEnv(t)
	for _, n := range []string{EnvEvidenceResourceKind, standinsource.EnvListURL, standinsource.EnvListTokenFile} {
		delete(e, n)
	}
	c, closer, err := ucBuild(t, e)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if c.Ports.Interpreter != nil || !slices.Contains(c.UnderstandingUnbuilt, EnvEvidenceResourceKind) || !slices.Contains(c.UnderstandingUnbuilt, standinsource.EnvListURL) {
		t.Errorf("interpreter %v, gaps %v; want none and the epoch settings named", c.Ports.Interpreter, c.UnderstandingUnbuilt)
	}
}

// EVD-07 slice 4 (A1250, AGENT-16): the epoch is read from a list the settings name by its source and its kind. Either one missing is a named gap, never a read of a list nobody named.
func TestTheListTheEpochIsReadFromIsNamedBySettings(t *testing.T) {
	for _, name := range []string{EnvEvidenceSourceCase, EnvEvidenceCaseKind} {
		e := epochSettings(t)
		delete(e, name)
		setup, gap, err := epochSetupFrom(Env{Getenv: e.get})
		if err != nil || setup != nil || !slices.Contains(gap, name) {
			t.Errorf("without %s: setup %v, gap %v, err %v; want no setup and the setting named", name, setup, gap, err)
		}
	}
}
