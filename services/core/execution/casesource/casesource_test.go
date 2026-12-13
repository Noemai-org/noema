package casesource_test

// A707, A949, A1037 (REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-13, AGENT-16): the case Site is built from two required settings, with no default, nothing dialled and no value
// in any error. Identifiers and the token are SYNTHETIC.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func env(m map[string]string) func(string) string { return func(n string) string { return m[n] } }

func tokenFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "case.token")
	if err := os.WriteFile(p, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}

// AGENT-16: with none of the settings there is no Site, no gap name and no error: the composition names its own gap.
func TestNoCaseSettingsBuildNothingAndNameNoMissingSetting(t *testing.T) {
	site, gaps, err := casesource.Build(env(nil))
	if site != nil || len(gaps) != 0 || err != nil {
		t.Fatalf("site %v, gaps %v, err %v; want none of them", site, gaps, err)
	}
}

// AGENT-16: some but not all of the settings give the names of the missing ones and no Site.
func TestSomeCaseSettingsNameTheMissingOnes(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"only the URL":   {casesource.EnvURL: "http://case.invalid:8080"},
		"only the token": {casesource.EnvExecutionTokenFile: "/synthetic/token"},
	} {
		site, gaps, err := casesource.Build(env(m))
		want := casesource.EnvExecutionTokenFile
		if _, ok := m[casesource.EnvExecutionTokenFile]; ok {
			want = casesource.EnvURL
		}
		if site != nil || err != nil || len(gaps) != 1 || gaps[0] != want {
			t.Errorf("%s: site %v, gaps %v, err %v; want only the gap %s", name, site, gaps, err, want)
		}
	}
}

// INV-03: both settings give both ports over one client, and nothing is dialled by building them.
func TestBothSettingsBuildASiteWithTheDispatcherAndTheRevalidatorAndDialNothing(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	site, gaps, err := casesource.Build(env(map[string]string{casesource.EnvURL: srv.URL, casesource.EnvExecutionTokenFile: tokenFile(t)}))
	if err != nil || len(gaps) != 0 || site == nil {
		t.Fatalf("site %v, gaps %v, err %v", site, gaps, err)
	}
	if d, err := site.Dispatcher(); err != nil || d == nil {
		t.Fatalf("dispatcher %v, err %v", d, err)
	}
	if r, err := site.Revalidator(); err != nil || r == nil {
		t.Fatalf("revalidator %v, err %v", r, err)
	}
	if calls.Load() != 0 {
		t.Fatalf("building the site made %d requests; nothing is dialled here", calls.Load())
	}
}

// AGENT-13: a setting that cannot be applied is an error that names the settings and quotes no URL, user, path or token.
func TestASettingThatCannotBeAppliedIsAnErrorThatNamesTheSettingAndQuotesNoValue(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"a URL that is not http(s)":   {casesource.EnvURL: "ftp://user:pw-marker@host.invalid", casesource.EnvExecutionTokenFile: tokenFile(t)},
		"a URL that carries a path":   {casesource.EnvURL: "http://case.invalid/path-marker", casesource.EnvExecutionTokenFile: tokenFile(t)},
		"a token file that is absent": {casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: "/synthetic/absent-marker/token"},
	} {
		site, _, err := casesource.Build(env(m))
		if site != nil || err == nil {
			t.Errorf("%s: site %v, err %v; want an error and no site", name, site, err)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, casesource.EnvURL) && !strings.Contains(msg, casesource.EnvExecutionTokenFile) {
			t.Errorf("%s: the error names no setting: %q", name, msg)
		}
		for _, leak := range []string{"pw-marker", "path-marker", "absent-marker", "case.invalid"} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: the error quotes %q: %q", name, leak, msg)
			}
		}
	}
}

// A1254 B2, REQ-EXE-003, REQ-CAP-002: the case Site's Dispatcher has an adapter for record_investigation_evidence (the escalation graph writes it), over the same client; with none it answers NO_ADAPTER_FOR_CAPABILITY.
func TestTheCaseSiteDispatchesTheEvidenceCapability(t *testing.T) {
	site, _, err := casesource.Build(env(map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: tokenFile(t)}))
	if err != nil || site == nil {
		t.Fatalf("site %v err %v", site, err)
	}
	d, err := site.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	got := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: bridge.CapRecordInvestigationEvidence, Params: map[string]any{}, TimeoutMS: 100})
	if got.RawCode == "NO_ADAPTER_FOR_CAPABILITY" {
		t.Errorf("the evidence capability has no adapter: %+v", got)
	}
}
