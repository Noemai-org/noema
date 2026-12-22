package effectsource_test

// SYNTHETIC. GW1 (A1330; REQ-VER-001; INV-14): the builder refuses what it cannot build from, and what it builds serves the verdict port.

import (
	"errors"
	"fmt"

	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
)

const binding = `{"kinds":{"x.thing":"t"},"commands":{"x.cap.make":{"kind":"x.thing","target_command":"make","subject_param":"ref"}},
"entities":{"made":{"kind":"x.thing","id_field":"id","fields":{},"effects":[{"command":"x.cap.make","id":"effect","fields":{"state":"DONE"}}]}}}`

func TestBuildRefusesWhatItCannotBuildFrom(t *testing.T) {
	for name, tc := range map[string]struct {
		tenant  string
		binding string
	}{"no tenant": {"", binding}, "no binding": {"ten_synthetic01", ""}, "not json": {"ten_synthetic01", "{"}, "no kinds": {"ten_synthetic01", `{"kinds":{},"commands":{},"entities":{}}`}} {
		if _, err := effectsource.Build(contractsTenant(tc.tenant), []byte(tc.binding), nil); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}

func TestTheBuiltConnectorAnswersFindEffectWithTheReadCredentialOnly(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := effectsource.Build("ten_synthetic01", []byte(binding), map[string]effectsource.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	var src effectread.Source = c
	_, _, _, _ = src.EffectRows(context.Background(), "ten_synthetic01", "made", "x.thing:T1", "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12")
	for _, a := range seen {
		if a != "Bearer read-secret" {
			t.Errorf("a call carried %q", a)
		}
	}
}

func TestTheBuiltConnectorIsTheApplierAndTheStateReaderOfTheGovernedPorts(t *testing.T) { // GW1 (A1330, A1331): the ports of execution/bridge, with no adapter imported there
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := effectsource.Build("ten_synthetic01", []byte(binding), map[string]effectsource.Target{"t": {BaseURL: "http://127.0.0.1:1", ReadTokenFile: read, HTTP: &http.Client{}}})
	if err != nil {
		t.Fatal(err)
	}
	var _ interface {
		Apply(context.Context, contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse
	} = c
	var _ interface {
		ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error)
	} = c
}

func findEffectServer(t *testing.T, body string) *effectsource.Connector {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Synthetic", "true") // an answer the target does not label synthetic is not read (AGENT-25)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := effectsource.Build("ten_synthetic01", []byte(binding), map[string]effectsource.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheConnectorAnswersTheFindingWriterWithTheTargetsOwnAnswer(t *testing.T) { // GW1 (A1335, A1326 gap 8; INV-37, INV-38): FOUND, ABSENT_AUTHORITATIVE and NOT_YET_KNOWN, nothing else
	q := effectfinding.Query{TenantID: "ten_synthetic01", SubjectRef: "x.thing:T1", IdempotencyKey: "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"}
	head := `"schema_version":"1.0","operation":"find_effect","kind":"response"`
	for name, tc := range map[string]struct {
		body string
		kind effectverify.Kind
	}{
		"found":    {`{` + head + `,"result":"FOUND","effect":{"command":"make","effect_ref":"E1","applied_at":"2026-10-01T09:40:00Z"}}`, effectverify.Found},
		"absent":   {`{` + head + `,"result":"ABSENT_AUTHORITATIVE","as_of":"2026-10-01T09:41:00Z"}`, effectverify.AbsentAuthoritative},
		"not yet":  {`{` + head + `,"result":"NOT_YET_KNOWN"}`, effectverify.NotYetKnown},
		"nonsense": {`not json`, effectverify.NotYetKnown},
	} {
		a, err := findEffectServer(t, tc.body).FindEffect(context.Background(), q)
		if err != nil || a.Kind != tc.kind {
			t.Errorf("%s: %+v %v, want %s", name, a, err, tc.kind)
		}
		if tc.kind == effectverify.Found && (a.Effect == nil || a.Effect.EffectRef != "E1" || a.Effect.AppliedAt.IsZero()) {
			t.Errorf("%s: the found effect is %+v", name, a.Effect)
		}
	}
}

func TestAConnectorOfSeveralTenantsAnswersEachAndRefusesAnyOther(t *testing.T) { // GW1 (A1343): case 5 plays its variants in three tenants; a tenant not served is refused, never answered
	var tenants []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenants = append(tenants, r.URL.Query().Get("tenant_id"))
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := effectsource.BuildFor([]contracts.CommonV1TenantId{"ten_synthetic01", "ten_synthetic02"}, []byte(binding), map[string]effectsource.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []contracts.CommonV1TenantId{"ten_synthetic01", "ten_synthetic02", "ten_synthetic03"} {
		_, _, _, _ = c.EffectRows(context.Background(), tenant, "made", "x.thing:T1", "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12")
	}
	if len(tenants) != 2 || tenants[0] != "ten_synthetic01" || tenants[1] != "ten_synthetic02" {
		t.Errorf("the target was asked for %v: each served tenant once and the unserved one never", tenants)
	}
	if _, err := effectsource.BuildFor(nil, []byte(binding), nil); err == nil {
		t.Error("no tenant was accepted")
	}
}

const stateBody = `{"schema_version":"1.0","operation":"read_state","kind":"response","as_of":"2026-10-01T09:40:00Z","version_token":"%s","state":{},"corrections":[]}`

// A1425 (GW1; REQ-RES-001; INV-17, INV-19): the connector gives the version token of one subject from its own read_state with the read credential, as the session's tenant, and gives none
// (an error) for an answer with an empty token, a tenant it does not serve or a target that does not answer.
func TestTheConnectorGivesTheTargetsVersionTokenOfASubjectOrNone(t *testing.T) {
	for name, tc := range map[string]struct {
		body, tenant, want string
		wantErr            bool
	}{
		"a token is given as it is":  {fmt.Sprintf(stateBody, "Opaque-9f:1"), "ten_synthetic01", "Opaque-9f:1", false},
		"an empty token is none":     {fmt.Sprintf(stateBody, ""), "ten_synthetic01", "", true},
		"another tenant is refused":  {fmt.Sprintf(stateBody, "v1"), "ten_synthetic09", "", true},
		"an answer off the contract": {`not json`, "ten_synthetic01", "", true},
	} {
		tok, err := findEffectServer(t, tc.body).VersionToken(context.Background(), tc.tenant, "x.thing:T1")
		if (err != nil) != tc.wantErr || tok != tc.want {
			t.Errorf("%s: token %q err %v, want %q (error %v)", name, tok, err, tc.want, tc.wantErr)
		}
	}
}

// gw1-run-19 (REQ-RES-001; AGENT-13): a refused version read says which refusal it was by a typed cause, not by its text: a subject or tenant the connector does not hold, a status the target answered, or
// an answer not labelled synthetic.
func TestARefusedVersionReadNamesItsCause(t *testing.T) {
	_, err := findEffectServer(t, fmt.Sprintf(stateBody, "v1")).VersionToken(context.Background(), "ten_synthetic09", "x.thing:T1")
	if !errors.Is(err, effectsource.ErrSubjectNotHeld) {
		t.Errorf("another tenant: %v, want ErrSubjectNotHeld", err)
	}
	_, err = findEffectServer(t, fmt.Sprintf(stateBody, "v1")).VersionToken(context.Background(), "ten_synthetic01", "y.other:T1")
	if !errors.Is(err, effectsource.ErrSubjectNotHeld) {
		t.Errorf("a subject of no bound kind: %v, want ErrSubjectNotHeld", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	t.Cleanup(srv.Close)
	read := filepath.Join(t.TempDir(), "read")
	if werr := os.WriteFile(read, []byte("read-secret"), 0o600); werr != nil {
		t.Fatal(werr)
	}
	c, berr := effectsource.Build("ten_synthetic01", []byte(binding), map[string]effectsource.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, HTTP: srv.Client()}})
	if berr != nil {
		t.Fatal(berr)
	}
	_, err = c.VersionToken(context.Background(), "ten_synthetic01", "x.thing:T1")
	var rs effectsource.ReadStatusError
	if !errors.As(err, &rs) || rs.Status != http.StatusNotFound {
		t.Errorf("a 404: %v, want ReadStatusError{404}", err)
	}
}

// targetOf serves the state of any subject for exactly one tenant, as a reference target does (a read for another tenant is a 403), and counts its reads.
func targetOf(t *testing.T, tenant string, reads *int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*reads++
		if r.URL.Query().Get("tenant_id") != tenant {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("X-Test-Synthetic", "true")
		_, _ = w.Write([]byte(fmt.Sprintf(stateBody, "v-"+tenant)))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A1480 (GW1; REQ-SEC-004, INV-11): each tenant has its own target. A target named `<name>@<tenant>` is that tenant's, with its own address and credential files; a tenant with none reads the plain one, and
// a tenant reading another tenant's target is still refused by that target. A key naming a tenant the connector does not serve is an error.
func TestATenantReadsItsOwnTargetAndNeverAnotherTenantsTarget(t *testing.T) {
	var alphaReads, betaReads int
	alpha, beta := targetOf(t, "ten_synthetic01", &alphaReads), targetOf(t, "ten_synthetic02", &betaReads)
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	tenants := []contracts.CommonV1TenantId{"ten_synthetic01", "ten_synthetic02"}
	shared, err := effectsource.BuildFor(tenants, []byte(binding), map[string]effectsource.Target{"t": {BaseURL: alpha, ReadTokenFile: read, HTTP: http.DefaultClient}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shared.VersionToken(context.Background(), "ten_synthetic02", "x.thing:T1"); !errors.Is(err, effectsource.ErrSubjectNotHeld) && !errors.As(err, new(effectsource.ReadStatusError)) {
		t.Fatalf("beta read alpha's target and got %v, want a refusal", err)
	}
	own, err := effectsource.BuildFor(tenants, []byte(binding), map[string]effectsource.Target{
		"t":                 {BaseURL: alpha, ReadTokenFile: read, HTTP: http.DefaultClient},
		"t@ten_synthetic02": {BaseURL: beta, ReadTokenFile: read, HTTP: http.DefaultClient},
	})
	if err != nil {
		t.Fatal(err)
	}
	betaReads, alphaReads = 0, 0
	for tenant, want := range map[string]string{"ten_synthetic01": "v-ten_synthetic01", "ten_synthetic02": "v-ten_synthetic02"} {
		if tok, err := own.VersionToken(context.Background(), tenant, "x.thing:T1"); err != nil || tok != want {
			t.Errorf("%s: token %q, %v, want %q", tenant, tok, err, want)
		}
	}
	if alphaReads != 1 || betaReads != 1 {
		t.Errorf("alpha's target was read %d times and beta's %d, want once each", alphaReads, betaReads)
	}
	if _, err := effectsource.BuildFor(tenants, []byte(binding), map[string]effectsource.Target{"t": {BaseURL: alpha, ReadTokenFile: read, HTTP: http.DefaultClient}, "t@ten_synthetic09": {BaseURL: beta, ReadTokenFile: read, HTTP: http.DefaultClient}}); err == nil {
		t.Error("a target of a tenant the connector does not serve was accepted")
	}
}
