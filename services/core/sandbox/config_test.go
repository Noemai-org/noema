package sandbox

import (
	"errors"
	"testing"
	"time"
)

// Founder values are config with no default in code (design v3.2 section 15; AGENT-16).
func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestEveryFounderValueIsRequired(t *testing.T) {
	all := map[string]string{EnvOpenSignup: "false", EnvReadinessTTL: "24h", EnvMaxBodyBytes: "1048576"}
	if c, err := LoadConfig(env(all)); err != nil || c.OpenSignup || c.ReadinessTTL != 24*time.Hour || c.MaxBodyBytes != 1048576 {
		t.Fatalf("%+v %v", c, err)
	}
	for k := range all {
		m := map[string]string{}
		for k2, v := range all {
			if k2 != k {
				m[k2] = v
			}
		}
		if _, err := LoadConfig(env(m)); !errors.Is(err, ErrConfigMissing) {
			t.Errorf("without %s: want ErrConfigMissing, got %v", k, err)
		}
	}
}

func TestBadValuesAreRefused(t *testing.T) {
	good := map[string]string{EnvOpenSignup: "true", EnvReadinessTTL: "1h", EnvMaxBodyBytes: "10"}
	for k, bad := range map[string]string{EnvOpenSignup: "yes", EnvReadinessTTL: "0s", EnvMaxBodyBytes: "0"} {
		m := map[string]string{}
		for k2, v := range good {
			m[k2] = v
		}
		m[k] = bad
		if _, err := LoadConfig(env(m)); !errors.Is(err, ErrConfigInvalid) {
			t.Errorf("%s=%s: want ErrConfigInvalid, got %v", k, bad, err)
		}
	}
	m := map[string]string{EnvOpenSignup: "true", EnvReadinessTTL: "-1h", EnvMaxBodyBytes: "10"}
	if _, err := LoadConfig(env(m)); !errors.Is(err, ErrConfigInvalid) {
		t.Fatal("a negative lifetime is invalid")
	}
}
