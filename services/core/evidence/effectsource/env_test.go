package effectsource_test

// SYNTHETIC. GW1 (A1330; AGENT-13): the three settings of a governed connector: none builds nothing, some names the missing, all builds, and no error quotes a value.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
)

func settings(t *testing.T, targets string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	read, wr := write("read", "read-secret"), write("write", "write-secret")
	if targets == "" {
		targets = `{"t":{"base_url":"http://127.0.0.1:1","read_token_file":"` + read + `","write_token_file":"` + wr + `"}}`
	}
	return map[string]string{effectsource.EnvBindingFile: write("binding.json", binding), effectsource.EnvTargetsFile: write("targets.json", targets), effectsource.EnvTenant: "ten_synthetic01"}
}

func TestFromEnvWithNoSettingBuildsNothingAndWithSomeNamesTheMissing(t *testing.T) {
	if c, missing, err := effectsource.FromEnv(func(string) string { return "" }); c != nil || missing != nil || err != nil {
		t.Fatalf("none: %v %v %v", c, missing, err)
	}
	all := settings(t, "")
	delete(all, effectsource.EnvTargetsFile)
	c, missing, err := effectsource.FromEnv(func(n string) string { return all[n] })
	if c != nil || err != nil || len(missing) != 1 || missing[0] != effectsource.EnvTargetsFile {
		t.Fatalf("one missing: %v %v %v", c, missing, err)
	}
}

func TestFromEnvBuildsFromAllThree(t *testing.T) {
	all := settings(t, "")
	c, missing, err := effectsource.FromEnv(func(n string) string { return all[n] })
	if c == nil || missing != nil || err != nil {
		t.Fatalf("%v %v %v", c, missing, err)
	}
}

func TestFromEnvRefusesWhatItCannotApplyAndQuotesNoValue(t *testing.T) {
	for name, targets := range map[string]string{"not json": "{", "empty": "{}", "an unknown member": `{"t":{"base_url":"http://127.0.0.1:1","read_token_file":"/x","extra":1}}`, "no credential file": `{"t":{"base_url":"http://127.0.0.1:1","read_token_file":"/nonexistent/secret-path"}}`} {
		all := settings(t, targets)
		_, _, err := effectsource.FromEnv(func(n string) string { return all[n] })
		if err == nil {
			t.Errorf("%s: built", name)
			continue
		}
		if strings.Contains(err.Error(), "secret-path") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%s: the error quotes a value: %v", name, err)
		}
	}
}
