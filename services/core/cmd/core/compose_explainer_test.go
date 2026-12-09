package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// EXP-01 composition (A155, A787; REQ-EXP-002, REQ-AUD-002, REQ-RES-003; AGENT-16, INV-11, INV-14). All data SYNTHETIC.

type noCandidate struct{}

func (noCandidate) Resolved(context.Context, factsource.Scope, contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	return factsource.CandidateItem{}, false, nil
}

// verifiedPack is what packload hands the composition for the shipped pack: the template files and the limits files by their pinned paths (read without the hash check, which
// packload's own tests and packcheck make).
func verifiedPack(t *testing.T) packload.Pack {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "packs", "fintech")
	v := packload.Pack{ExplanationTemplates: map[string][]byte{}, Limits: map[string][]byte{}}
	for _, rel := range []string{"templates/en-NG.json", "templates/en-NG.forbidden.json"} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		v.ExplanationTemplates["fintech/"+rel] = raw
	}
	entries, err := os.ReadDir(filepath.Join(root, "limits"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			raw, err := os.ReadFile(filepath.Join(root, "limits", e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			v.Limits["fintech/limits/"+e.Name()] = raw
		}
	}
	return v
}

func explainerSettingsFor(t *testing.T) envMap {
	t.Helper()
	dsn, keys, data := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dsn, "ten_aa"), []byte("postgres://synthetic@127.0.0.1:1/db\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	writeKey(t, keys, "core-explainer.ed25519.1.key", aSeed, 0o400)
	table := filepath.Join(data, "currencies.json")
	if err := os.WriteFile(table, []byte(`{"currencies":{"NGN":{"exponent":2}}}`), 0o400); err != nil {
		t.Fatal(err)
	}
	return envMap{EnvExplainerDSNDir: dsn, EnvExplainerKeyFile: filepath.Join(keys, "core-explainer.ed25519.1.key"), EnvExplainerKeyMaxActive: "2", EnvExplainerTimeout: "5000",
		EnvExplainerSourceLabel: "SYNTHETIC bank records", EnvExplainerZone: "Africa/Lagos", EnvExplainerCaseCapability: "test.capability.open_case", EnvCurrenciesFile: table}
}

func explainerInput(t *testing.T, e envMap) explainerIn {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	pool, err := pgxpool.New(context.Background(), "postgres://synthetic@127.0.0.1:1/db") // lazy: nothing is dialled until a read
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return explainerIn{Env: osEnv(e), Clock: clk, IDs: ids.New(clk, nil), TrustLogins: map[string]*pgxpool.Pool{"ten_aa": pool}, SubjectSlot: "subject_resource",
		Pack:     []byte(`{"explanation_advice":{"SETTLEMENT_PENDING":["DO_NOT_RESEND"]},"understanding":{"locales":[{"code":"en-NG","label":"x"},{"code":"pcm","label":"y"}]}}`),
		Verified: verifiedPack(t), Candidates: noCandidate{}}
}

func buildFrom(t *testing.T, in explainerIn) (bool, []string, error) {
	t.Helper()
	ex, gaps, closer, err := buildExplainer(context.Background(), in)
	if closer != nil {
		t.Cleanup(closer)
	}
	return ex != nil, gaps, err
}

func TestWithNoExplainerSettingThereIsNoExplainerAndNoExtraGap(t *testing.T) {
	if built, gaps, err := buildFrom(t, explainerInput(t, envMap{})); built || gaps != nil || err != nil {
		t.Fatalf("built %v, gaps %v, err %v", built, gaps, err)
	}
}

func TestTheExplainerIsBuiltWhenEveryInputIsGiven(t *testing.T) {
	in := explainerInput(t, explainerSettingsFor(t))
	ex, gaps, closer, err := buildExplainer(context.Background(), in)
	if closer != nil {
		defer closer()
	}
	if err != nil || ex == nil || len(gaps) != 0 {
		t.Fatalf("explainer %v, gaps %v, err %v", ex, gaps, err)
	}
	// A tenant with no login gets no answer and borrows no other tenant's login (INV-11).
	_, err = ex.Explain(context.Background(), explanation.Subject{TenantID: "ten_zz", PrincipalID: "usr_synthetic"}, "dec_synthetic01")
	if !errors.Is(err, errNoExplainerLogin) {
		t.Fatalf("another tenant: %v", err)
	}
}

func TestEveryMissingInputIsNamedAndNothingStandsInForIt(t *testing.T) {
	for want, remove := range map[string]func(*explainerIn){
		"explainer: pinned templates":                           func(in *explainerIn) { in.Verified = packload.Pack{} },
		"explainer: candidate reader":                           func(in *explainerIn) { in.Candidates = nil },
		"explainer: pack locales":                               func(in *explainerIn) { in.Pack = []byte(`{"explanation_advice":{"A":["B"]}}`) },
		"explainer: Trust logins (NOEMA_TRUST_DSN_DIR)":         func(in *explainerIn) { in.TrustLogins = nil },
		"explainer: " + EnvEvidenceTransactionSlot + " missing": func(in *explainerIn) { in.SubjectSlot = "" },
		"explainer: pack advice":                                func(in *explainerIn) { in.Pack = []byte(`{"understanding":{"locales":[{"code":"en-NG","label":"x"}]}}`) },
	} {
		in := explainerInput(t, explainerSettingsFor(t))
		remove(&in)
		if built, gaps, err := buildFrom(t, in); built || err != nil || !reflect.DeepEqual(gaps, []string{want}) {
			t.Errorf("%s: built %v, gaps %v, err %v", want, built, gaps, err)
		}
	}
}

// The three settings the bench profile already gives (A787) ask for an explainer: the rest is named, and no file of theirs is read until all is there.
func TestThePartialBenchSettingsAreNamedGapsAndNothingIsRead(t *testing.T) {
	in := explainerInput(t, envMap{EnvExplainerDSNDir: "/nowhere", EnvExplainerKeyFile: "/nowhere/key", EnvExplainerKeyMaxActive: "2"})
	in.Verified, in.Candidates = packload.Pack{}, nil
	built, gaps, err := buildFrom(t, in)
	want := []string{}
	for _, n := range []string{EnvExplainerTimeout, EnvExplainerSourceLabel, EnvExplainerZone, EnvExplainerCaseCapability, EnvCurrenciesFile} {
		want = append(want, "explainer: "+n+" missing")
	}
	want = append(want, "explainer: pinned templates", "explainer: candidate reader")
	if built || err != nil || !reflect.DeepEqual(gaps, want) {
		t.Fatalf("built %v, err %v, gaps %q", built, err, gaps)
	}
}

func TestAPresentButInvalidExplainerSettingStopsTheStartAndNamesItNeverTheValue(t *testing.T) {
	for setting, value := range map[string]string{EnvExplainerTimeout: "soon", EnvExplainerZone: "Nowhere/Atall", EnvExplainerKeyMaxActive: "zero",
		EnvExplainerNoWriteOutcome: "Not An Outcome", EnvCurrenciesFile: "/no/such/table.json"} {
		e := explainerSettingsFor(t)
		e[setting] = value
		built, _, err := buildFrom(t, explainerInput(t, e))
		if built || err == nil || !strings.Contains(err.Error(), setting) || strings.Contains(err.Error(), value) {
			t.Errorf("%s: built %v, err %v", setting, built, err)
		}
	}
}

func TestTheProcessNamesTheExplainerGapsOnReadyz(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	env := envMap{EnvExplainerDSNDir: "/nowhere", EnvExplainerKeyFile: "/nowhere/key", EnvExplainerKeyMaxActive: "2"}
	p, err := newProcess(context.Background(), osEnv(env), clk, ids.New(clk, nil), io.Discard, productionDeps())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	res := httptest.NewRecorder()
	p.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	for _, want := range []string{"explainer: " + EnvExplainerTimeout + " missing", "explainer: pinned templates"} {
		if !strings.Contains(res.Body.String(), want) {
			t.Errorf("/readyz does not name %q: %s", want, res.Body.String())
		}
	}
}
