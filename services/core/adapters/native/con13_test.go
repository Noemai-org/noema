package native_test

// CON-13 (REQ-CAP-007; INV-07; versioned contracts): two findings of the conformance suite (services/core/platform/connectorsdk/conformance). SYNTHETIC.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func versionedConnector(t *testing.T, version string, hits *int) *native.Connector {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("X-Mock-Synthetic", "true")
		if strings.HasPrefix(r.URL.Path, "/v1/effects/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": version, "operation": "find_effect", "kind": "response", "result": "FOUND", "effect": map[string]any{"command": "x.cap.make", "effect_ref": "eff_1", "applied_at": "2026-12-11T09:00:01Z"}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": version, "operation": "apply", "kind": "response", "result": "APPLIED", "effect": map[string]any{"command": "x.cap.make", "effect_ref": "eff_1", "applied_at": "2026-12-11T09:00:01Z"}})
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	read, write := filepath.Join(dir, "read"), filepath.Join(dir, "write")
	for p, v := range map[string]string{read: "r", write: "w"} {
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := native.ParseBinding([]byte(`{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_from_grant":true}},"entities":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	c, err := native.New(effTenant, b, map[string]native.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func resultOf(raw []byte) string {
	var head struct {
		Result string `json:"result"`
		Class  string `json:"transport_class"`
	}
	_ = json.Unmarshal(raw, &head)
	return head.Result + " " + head.Class
}

func TestARequestOfAnotherContractVersionIsRefusedAndNothingIsSent(t *testing.T) {
	hits := 0
	c := versionedConnector(t, "1.0", &hits)
	r := applyOf(nil)
	r.SchemaVersion = "2.0"
	if got := resultOf(c.Apply(t.Context(), r)); got != "REFUSED " || hits != 0 {
		t.Fatalf("%q, %d requests reached the target", got, hits)
	}
	r.SchemaVersion = "1.7"
	if got := resultOf(c.Apply(t.Context(), r)); got != "APPLIED " {
		t.Fatalf("%q", got)
	}
}

func TestAnAnswerOfAnotherContractVersionIsNotPassedOn(t *testing.T) {
	hits := 0
	c := versionedConnector(t, "2.0", &hits)
	if got := resultOf(c.Apply(t.Context(), applyOf(nil))); got != "TRANSPORT_UNKNOWN UNPARSEABLE" {
		t.Fatalf("an apply answer of version 2.0 was passed on: %q", got)
	}
	raw := c.FindEffect(t.Context(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: effTenant, SubjectRef: effSubject, IdempotencyKey: effKey})
	if got := resultOf(raw); got != "NOT_YET_KNOWN " {
		t.Fatalf("a find_effect answer of version 2.0 was passed on: %q", got)
	}
}
