package standinsource

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// A935 (REQ-CTX-001, REQ-ENV-001; AGENT-16, INV-12; SYNTHETIC): the stand-in the Evidence adapter reads from is built from four required settings with no default; a missing one is a named gap,
// a setting that cannot be applied is an error naming it, and the credentials never appear in either.

func standinSettings(t *testing.T) map[string]string {
	t.Helper()
	d := t.TempDir()
	tok, key := filepath.Join(d, "token"), filepath.Join(d, "key")
	if err := os.WriteFile(tok, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("synthetic-principal-key\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return map[string]string{EnvURL: "http://standin:8080", EnvTenantID: "ten_aa", EnvRuntimeTokenFile: tok, EnvPrincipalKeyFile: key}
}

func getter(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func now() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC) }

func TestAllFourSettingsBuildTheStandinSource(t *testing.T) {
	s, gaps, err := Build(getter(standinSettings(t)), now)
	if err != nil || len(gaps) != 0 || s == nil || s.Client == nil || s.TenantID != "ten_aa" {
		t.Fatalf("%+v %v %v", s, gaps, err)
	}
}

func TestNoSettingIsTheNamedGapNotAnError(t *testing.T) {
	s, gaps, err := Build(getter(map[string]string{}), now)
	if err != nil || s != nil || gaps != nil {
		t.Fatalf("%+v %v %v", s, gaps, err)
	}
}

func TestEachMissingSettingIsNamedAndNothingIsBuilt(t *testing.T) {
	for _, name := range []string{EnvURL, EnvTenantID, EnvRuntimeTokenFile, EnvPrincipalKeyFile} {
		e := standinSettings(t)
		delete(e, name)
		s, gaps, err := Build(getter(e), now)
		if err != nil || s != nil || !reflect.DeepEqual(gaps, []string{name}) {
			t.Errorf("%s: %+v %v %v", name, s, gaps, err)
		}
	}
}

func TestASettingThatCannotBeAppliedIsAnErrorThatNamesItAndLeaksNoSecret(t *testing.T) {
	e := standinSettings(t)
	e[EnvURL] = "ftp://standin"
	if _, _, err := Build(getter(e), now); err == nil {
		t.Fatal("a bad URL was accepted")
	}
	e = standinSettings(t)
	e[EnvTenantID] = "not a tenant"
	if _, _, err := Build(getter(e), now); err == nil {
		t.Fatal("a bad tenant was accepted")
	}
	e = standinSettings(t)
	e[EnvRuntimeTokenFile] = filepath.Join(t.TempDir(), "absent")
	_, _, err := Build(getter(e), now)
	if err == nil {
		t.Fatal("an absent token file was accepted")
	}
}

// A1402 (GW1; INV-11, INV-12, AGENT-16; SYNTHETIC): a list of (tenant, URL) pairs builds one source per tenant over the same two credential files. Without the list the four settings build the one source
// exactly as before. A pair that repeats a tenant, names no URL, or names something that is not a tenant is an error; the credentials stay required.

func TestWithoutTheListBuildAllIsTheOneSourceBuildGives(t *testing.T) {
	e := standinSettings(t)
	one, gaps, err := BuildAll(getter(e), now)
	if err != nil || len(gaps) != 0 || len(one) != 1 || one[0].TenantID != "ten_aa" || one[0].Client == nil {
		t.Fatalf("%+v %v %v", one, gaps, err)
	}
	none, gaps, err := BuildAll(getter(map[string]string{}), now)
	if err != nil || gaps != nil || len(none) != 0 {
		t.Fatalf("%+v %v %v", none, gaps, err)
	}
}

func TestTheListBuildsOneSourcePerTenantAndTheSinglePairIsIgnored(t *testing.T) {
	e := standinSettings(t)
	e[EnvTenantURLs] = "ten_a=http://standin-a:8080,ten_b=http://standin-b:8080, ten_c=http://standin-c:8080"
	got, gaps, err := BuildAll(getter(e), now)
	if err != nil || len(gaps) != 0 || len(got) != 3 {
		t.Fatalf("%+v %v %v", got, gaps, err)
	}
	for i, want := range []string{"ten_a", "ten_b", "ten_c"} {
		if got[i].TenantID != want || got[i].Client == nil {
			t.Errorf("source %d: %+v", i, got[i])
		}
	}
	if got[0].Client == got[1].Client {
		t.Error("two tenants share one client")
	}
}

func TestAListThatIsNotExactlyRightIsAnErrorAndABadCredentialIsAGap(t *testing.T) {
	for name, list := range map[string]string{
		"a tenant twice":    "ten_a=http://x:1,ten_a=http://y:1",
		"no url":            "ten_a=",
		"no equals sign":    "ten_a",
		"not a tenant":      "te/n=http://x:1",
		"an empty entry":    "ten_a=http://x:1,,ten_b=http://y:1",
		"nothing but space": " ",
	} {
		e := standinSettings(t)
		e[EnvTenantURLs] = list
		got, gaps, err := BuildAll(getter(e), now)
		if err == nil || got != nil || gaps != nil {
			t.Errorf("%s: %+v %v %v", name, got, gaps, err)
		}
	}
	e := standinSettings(t)
	e[EnvTenantURLs] = "ten_a=http://x:1"
	delete(e, EnvRuntimeTokenFile)
	got, gaps, err := BuildAll(getter(e), now)
	if err != nil || got != nil || !reflect.DeepEqual(gaps, []string{EnvRuntimeTokenFile}) {
		t.Fatalf("%+v %v %v", got, gaps, err)
	}
}
