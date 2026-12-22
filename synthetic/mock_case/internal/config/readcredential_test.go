package config

import (
	"strings"
	"testing"
)

// A1094: the read credential is its own file. One equal to the runtime or the bench (oracle) credential, or too short, stops the service.
func TestTheReadCredentialIsItsOwn(t *testing.T) {
	files := map[string]string{"/r": strings.Repeat("r", 48), "/b": strings.Repeat("b", 48), "/own": strings.Repeat("o", 48), "/short": "x"}
	base := map[string]string{"MOCK_CASE_RUNTIME_TOKEN_FILE": "/r", "MOCK_CASE_BENCH_TOKEN_FILE": "/b", "MOCK_CASE_DB_HOST": "db",
		"MOCK_CASE_DB_APP_PASSWORD_FILE": "/own", "MOCK_CASE_DB_ADMIN_PASSWORD_FILE": "/own", "MOCK_CASE_BENCH_BIND_VIA": "db"}
	read := func(p string) ([]byte, error) { return []byte(files[p]), nil }
	for name, c := range map[string]struct {
		path string
		ok   bool
	}{"its own": {"/own", true}, "unset": {"", true}, "the runtime one": {"/r", false}, "the bench one": {"/b", false}, "too short": {"/short", false}} {
		env := map[string]string{"MOCK_CASE_READ_TOKEN_FILE": c.path}
		for k, v := range base {
			env[k] = v
		}
		cfg, err := Load(func(k string) string { return env[k] }, read)
		if c.ok != (err == nil) {
			t.Errorf("%s: err = %v", name, err)
		}
		if c.ok && err == nil && (cfg.ReadToken != "") != (c.path != "") {
			t.Errorf("%s: ReadToken set = %v", name, cfg.ReadToken != "")
		}
	}
}
