package main

// The facade's settings (BEN-39 M2; AGENT-16, REQ-OPS-003): every setting is required, none has a default, and an error names the setting, never its value.

import (
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		EnvListenAddr:      "127.0.0.1:0",
		EnvCoreBaseURL:     "https://core.invalid:8080",
		EnvIntakeTimeout:   "2s",
		EnvIntakeMaxBody:   "65536",
		EnvMaxReplyBytes:   "65536",
		EnvProtocolVersion: "2000-01-01",
		EnvTLSCertFile:     sharedPKI.certFile,
		EnvTLSKeyFile:      sharedPKI.keyFile,
		EnvTLSCAFile:       sharedPKI.ca,
	}
}

func getenvOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSettingsLoadWhenEveryOneIsGiven(t *testing.T) {
	s, err := loadSettings(getenvOf(validEnv()))
	if err != nil {
		t.Fatalf("valid settings refused: %v", err)
	}
	if s.base.String() != "https://core.invalid:8080" || s.maxBody != 65536 || s.maxReply != 65536 || s.protocolVersion != "2000-01-01" || s.callTimeout.Milliseconds() != 2000 {
		t.Fatalf("settings not read as given: %+v", s)
	}
}

// AGENT-16: no setting has a default; the facade refuses to start without each one.
func TestEverySettingIsRequired(t *testing.T) {
	for name := range validEnv() {
		env := validEnv()
		delete(env, name)
		_, err := loadSettings(getenvOf(env))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("missing %s: want an error naming it, got %v", name, err)
		}
	}
}

func TestInvalidSettingsAreRefusedWithoutEchoingTheValue(t *testing.T) {
	cases := map[string][]string{
		EnvCoreBaseURL:     {"ftp://core.invalid", "http://core.invalid:8080", "HTTP://core.invalid", "https://core.invalid/v1", "http://u:SECRETVALUE@core.invalid", "http://core.invalid?a=SECRETVALUE", "http://core.invalid#SECRETVALUE", "core.invalid:8080", "http://"},
		EnvIntakeTimeout:   {"0", "0s", "-1s", "1.5", "SECRETVALUE", "2000"},
		EnvIntakeMaxBody:   {"0", "SECRETVALUE", "1e6"},
		EnvMaxReplyBytes:   {"0", "SECRETVALUE"},
		EnvProtocolVersion: {"latest", "SECRETVALUE", "2000-1-1"},
		EnvListenAddr:      {"SECRETVALUE"},
	}
	for name, values := range cases {
		for _, v := range values {
			env := validEnv()
			env[name] = v
			_, err := loadSettings(getenvOf(env))
			if err == nil {
				t.Fatalf("%s=%q accepted", name, v)
			}
			if !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "SECRETVALUE") {
				t.Fatalf("%s=%q: the error must name the setting and never its value: %v", name, v, err)
			}
		}
	}
}
