package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// A754, A770 (REQ-CTX-008, AGENT-16; INV-14): the injection Recorder is built per tenant over the evidence login and the core-evidence key, with a required record timeout and no default.
func evSettings(t *testing.T) envMap {
	t.Helper()
	dsn, keys := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dsn, "ten_aa"), []byte("postgres://synthetic@127.0.0.1:1/db\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	writeKey(t, keys, "core-evidence.ed25519.1.key", aSeed, 0o400)
	return envMap{EnvEvidenceDSNDir: dsn, EnvEvidenceKeyFile: filepath.Join(keys, "core-evidence.ed25519.1.key"), EnvEvidenceKeyMaxActive: "2", EnvEvidenceRecordTimeout: "5000", EnvInvestigationRunTimeout: "30000"}
}

func evBuild(t *testing.T, e envMap) (interface{}, error) {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC))
	rec, closer, err := buildEvidenceRecorder(context.Background(), osEnv(e), clk, ids.New(clk, nil), nil)
	if closer != nil {
		t.Cleanup(closer)
	}
	if rec == nil {
		return nil, err
	}
	return rec, err
}

func TestTheInjectionRecorderIsBuiltOverTheEvidenceLoginAndKey(t *testing.T) {
	rec, err := evBuild(t, evSettings(t))
	if err != nil || rec == nil {
		t.Fatalf("recorder %v, err %v; want it built", rec, err)
	}
}

func TestWithNoEvidenceSettingThereIsNoRecorderAndNoError(t *testing.T) {
	if rec, err := evBuild(t, envMap{}); rec != nil || err != nil {
		t.Fatalf("recorder %v, err %v; want neither", rec, err)
	}
}

// The record timeout is required once the evidence login is configured: absent, zero or invalid stops the start and names the setting, never the value.
func TestTheRecordTimeoutIsRequiredAndNamedWhenInvalid(t *testing.T) {
	for name, set := range map[string]string{"absent": "", "zero": "0", "negative": "-5", "text": "soon", "equal to the run timeout": "30000", "over the run timeout": "40000"} {
		e := evSettings(t)
		if set == "" {
			delete(e, EnvEvidenceRecordTimeout)
		} else {
			e[EnvEvidenceRecordTimeout] = set
		}
		rec, err := evBuild(t, e)
		if rec != nil || err == nil || !strings.Contains(err.Error(), EnvEvidenceRecordTimeout) || (set != "" && strings.Contains(err.Error(), set)) {
			t.Errorf("%s: recorder %v, err %v; want an error naming %s and no value", name, rec, err, EnvEvidenceRecordTimeout)
		}
	}
}
