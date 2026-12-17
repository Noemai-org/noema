package effectsource_test

// SYNTHETIC. GW1 (A1359; REQ-CTX-001, REQ-CTX-006; INV-11, INV-12, INV-19): the built connector reads one entity of one subject and the subjects a principal holds, as the tenant it was
// asked for, with the read credential only.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/evidence/entityread"
)

const readBinding = `{"kinds":{"x.thing":"t"},"commands":{},"entities":{"state":{"kind":"x.thing","id_field":"id","fields":{"status":{"fact":"status","values":{"ACTIVE":"ACTIVE"}}}}}}`

func readConnector(t *testing.T, seen *[]string) *effectsource.Connector {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.Header.Get("Authorization")+" "+r.URL.Path)
		w.Header().Set("X-Test-Synthetic", "true")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/principals/"):
			_, _ = w.Write([]byte(`{"account_refs":["S1"]}`))
		default:
			_, _ = w.Write([]byte(`{"schema_version":"1.0","operation":"read_state","kind":"response","tenant_id":"ten_synthetic01","subject_ref":"x.thing:S1","as_of":"2026-12-17T09:00:00Z","version_token":"v1","state":{"status":"ACTIVE"},"corrections":[]}`))
		}
	}))
	t.Cleanup(srv.Close)
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("read-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := effectsource.Build("ten_synthetic01", []byte(readBinding), map[string]effectsource.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheBuiltConnectorReadsOneEntityOfOneSubjectAsTheEntityreadConnector(t *testing.T) {
	var seen []string
	c := readConnector(t, &seen)
	var conn entityread.Connector = c
	got, err := conn.ReadEntity(context.Background(), "ten_synthetic01", "state", "x.thing:S1")
	if err != nil || len(got.Rows) != 1 || got.Rows[0]["status"] != "ACTIVE" || !got.Synthetic || !strings.HasPrefix(got.RawHash, "sha256:") || got.AsOf == "" {
		t.Fatalf("got %+v err %v", got, err)
	}
	for _, s := range seen {
		if !strings.HasPrefix(s, "Bearer read-secret ") {
			t.Errorf("a call carried %q", s)
		}
	}
	if _, err := conn.ReadEntity(context.Background(), "ten_other", "state", "x.thing:S1"); err == nil {
		t.Fatal("another tenant was read")
	}
}

func TestTheBuiltConnectorGivesTheSubjectsAPrincipalHolds(t *testing.T) {
	var seen []string
	c := readConnector(t, &seen)
	got, err := c.Owned(context.Background(), "ten_synthetic01", "x.thing", "prn_1")
	if err != nil || len(got) != 1 || got[0] != "x.thing:S1" {
		t.Fatalf("got %v err %v", got, err)
	}
	if _, err := c.Owned(context.Background(), "ten_other", "x.thing", "prn_1"); err == nil {
		t.Fatal("another tenant was read")
	}
}
