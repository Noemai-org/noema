package main

// PGE-02 (REQ-PGE-003; AGENT-16, AGENT-28): the command refuses to start without its configuration and without any one Founder value in it, and it starts nothing while the deployment's ports are not supplied.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/personpage/origin"
)

func full() map[string]any {
	return map[string]any{"origin": "https://me.example.test", "tenant": "ten_aa", "database_url_file": "/run/secrets/x", "listen": "127.0.0.1:0",
		"call_timeout_seconds": 5, "consent_lifetime_seconds": 600, "consent_freshness_seconds": 300, "mismatch_alert_count": 3, "request_lifetime_seconds": 120,
		"code_lifetime_seconds": 60, "assertion_max_life_seconds": 300, "skew_seconds": 30, "dpop_window_seconds": 60, "replay_cache_entries": 1000, "max_held_requests": 1000, "policy_version": "pol_test_1"}
}

func write(t *testing.T, m map[string]any) string {
	t.Helper()
	b, _ := json.Marshal(m)
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func none(string) string { return "" }

func TestItRefusesToStartWithNoConfigurationFile(t *testing.T) {
	var e bytes.Buffer
	if err := run(context.Background(), nil, none, &e); err == nil || !strings.Contains(err.Error(), "no configuration file") {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"-config", filepath.Join(t.TempDir(), "missing.json")}, none, &e); err == nil {
		t.Fatal("a missing file started")
	}
}

func TestItRefusesToStartWithoutAnyOneValueOfTheFile(t *testing.T) {
	for name := range full() {
		m := full()
		delete(m, name)
		var e bytes.Buffer
		err := run(context.Background(), []string{"-config", write(t, m)}, none, &e)
		if !errors.Is(err, origin.ErrNotConfigured) || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
}

func TestTheEnvironmentNamesTheFileToo(t *testing.T) {
	var e bytes.Buffer
	env := func(k string) string {
		if k == configEnv {
			return write(t, full())
		}
		return ""
	}
	if err := run(context.Background(), nil, env, &e); !errors.Is(err, errNoPorts) {
		t.Fatal(err)
	}
}

func TestWithAFullFileItStartsNothingWhileThePortsAreNotSupplied(t *testing.T) {
	var e bytes.Buffer
	if err := run(context.Background(), []string{"-config", write(t, full())}, none, &e); !errors.Is(err, errNoPorts) {
		t.Fatal(err)
	}
}
