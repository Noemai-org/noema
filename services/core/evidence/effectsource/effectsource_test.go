package effectsource_test

// SYNTHETIC. GW1 (A1330; REQ-VER-001; INV-14): the builder refuses what it cannot build from, and what it builds serves the verdict port.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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
