package config

import (
	"os"
	"path/filepath"
	"testing"
)

// SYNTHETIC. REQ-ENV-013 (Security): credentials are file-mounted and separate. The settings are those of the Compose file.

func env(t *testing.T, change map[string]string) func(string) string {
	t.Helper()
	files := map[string]string{"MOCK_RECORD_READ_CREDENTIAL_FILE": "r\n", "MOCK_RECORD_WRITE_CREDENTIAL_FILE": "w", "MOCK_RECORD_BENCH_CREDENTIAL_FILE": "b", "MOCK_RECORD_DSN_FILE": "postgres://x@h/db"}
	for k, v := range change {
		files[k] = v
	}
	out := map[string]string{}
	for k, v := range files {
		p := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
		out[k] = p
	}
	return func(k string) string { return out[k] }
}

func TestLoadReadsEverySecretFromItsFile(t *testing.T) {
	c, err := Load(env(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Read != "r" || c.Write != "w" || c.Bench != "b" || c.DSN != "postgres://x@h/db" || c.Addr != ":8108" || c.BenchAddr != ":8109" {
		t.Fatalf("%+v", c)
	}
}

func TestLoadRefusesASharedOrEmptyOrMissingSecret(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"read is write":  {"MOCK_RECORD_WRITE_CREDENTIAL_FILE": "r"},
		"read is bench":  {"MOCK_RECORD_BENCH_CREDENTIAL_FILE": "r"},
		"write is bench": {"MOCK_RECORD_BENCH_CREDENTIAL_FILE": "w"},
		"empty":          {"MOCK_RECORD_READ_CREDENTIAL_FILE": " \n"},
		"empty dsn":      {"MOCK_RECORD_DSN_FILE": ""},
	} {
		if _, err := Load(env(t, change)); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	if _, err := Load(func(string) string { return "" }); err == nil {
		t.Fatal("no settings were accepted")
	}
}
