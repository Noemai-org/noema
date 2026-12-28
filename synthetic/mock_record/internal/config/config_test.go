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
	out["MOCK_RECORD_TENANT_ID"], out["MOCK_RECORD_BENCH_BIND_VIA"] = "ten_synthetic01", "vellum-anchor"
	return func(k string) string { return out[k] }
}

func TestLoadReadsEverySecretFromItsFile(t *testing.T) {
	c, err := Load(env(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Read != "r" || c.Write != "w" || c.Bench != "b" || c.DSN != "postgres://x@h/db" || c.Addr != ":8108" || c.BenchAddr != "" || c.BenchBindVia != "vellum-anchor" || c.BenchPort != "8109" || c.TenantID != "ten_synthetic01" {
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

func with(base func(string) string, set map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := set[k]; ok {
			return v
		}
		return base(k)
	}
}

// A958, A959: the tenant is required, and so is exactly one listen setting for the truth listener; it never defaults.
func TestLoadNeedsATenantAndExactlyOneTruthListenSetting(t *testing.T) {
	const via, addr, lis = "MOCK_RECORD_BENCH_BIND_VIA", "MOCK_RECORD_BENCH_ADDR", "MOCK_RECORD_BENCH_LISTEN"
	for name, set := range map[string]map[string]string{
		"no listen setting": {via: ""},
		"via and addr":      {addr: "127.0.0.1:1"},
		"via and listen":    {lis: "127.0.0.1:1"},
		"addr and listen":   {via: "", addr: "127.0.0.1:1", lis: "127.0.0.1:2"},
		"no tenant":         {"MOCK_RECORD_TENANT_ID": ""},
		"not a tenant id":   {"MOCK_RECORD_TENANT_ID": "alpha"},
	} {
		if _, err := Load(with(env(t, nil), set)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, name := range []string{addr, lis} {
		if c, err := Load(with(env(t, nil), map[string]string{via: "", name: "127.0.0.1:1"})); err != nil || c.BenchAddr != "127.0.0.1:1" {
			t.Errorf("%s alone: %q %v", name, c.BenchAddr, err)
		}
	}
	if c, err := Load(with(env(t, nil), map[string]string{"MOCK_RECORD_BENCH_PORT": "9"})); err != nil || c.BenchPort != "9" {
		t.Errorf("port: %q %v", c.BenchPort, err)
	}
}
