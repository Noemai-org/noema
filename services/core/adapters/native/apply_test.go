package native_test

// SYNTHETIC. GW1 (A1320, A1333; REQ-CAP-007, REQ-EXE-011; INV-03, AGENT-16): what the connector sends for an apply. The subject is the grant's own subject whether the pack's parameter holds its
// reference or its ID or the pack has no such parameter, a parameter may be lowercased for the target, and a value that names another subject is never sent.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func applyConnector(t *testing.T, binding string, sent *map[string]any) *native.Connector {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, sent)
		w.Header().Set("X-Mock-Synthetic", "true")
		_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "response", "result": "APPLIED", "effect": map[string]any{"command": "make", "effect_ref": "eff_1", "applied_at": "2026-12-11T09:00:01Z"}})
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	read, write := filepath.Join(dir, "read"), filepath.Join(dir, "write")
	for p, v := range map[string]string{read: "r", write: "w"} {
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := native.ParseBinding([]byte(binding))
	if err != nil {
		t.Fatal(err)
	}
	c, err := native.New(effTenant, b, map[string]native.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func applyOf(params map[string]string) contracts.ActionConnectorV1ApplyRequest {
	p := map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{}
	for k, v := range params {
		b, _ := json.Marshal(v)
		p[k] = contracts.ActionConnectorV1ApplyRequestParamsValue(b)
	}
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: effTenant, SubjectRef: effSubject, Command: "make",
		IdempotencyKey: effKey, ExpectedVersion: "v1", SlotKey: "x.slot:T1", Params: p}
}

func applied(t *testing.T, r contracts.ActionConnectorV1ApplyResponse) bool {
	t.Helper()
	raw, _ := json.Marshal(r)
	var head struct {
		Result string `json:"result"`
	}
	_ = json.Unmarshal(raw, &head)
	return head.Result == "APPLIED"
}

func TestTheSubjectParameterMayHoldTheSubjectsReferenceOrItsID(t *testing.T) {
	var sent map[string]any
	c := applyConnector(t, `{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_param":"original_ref"}},"entities":{}}`, &sent)
	for name, value := range map[string]string{"the reference": effSubject, "the id": "T1"} {
		sent = nil
		if !applied(t, c.Apply(t.Context(), applyOf(map[string]string{"original_ref": value}))) || sent["params"].(map[string]any)["subject"] != "T1" {
			t.Errorf("%s: not applied with subject T1: %v", name, sent)
		}
	}
	sent = nil
	if applied(t, c.Apply(t.Context(), applyOf(map[string]string{"original_ref": "x.thing:T2"}))) || sent != nil {
		t.Errorf("another subject's reference was sent: %v", sent)
	}
	if applied(t, c.Apply(t.Context(), applyOf(map[string]string{"original_ref": "T2"}))) || sent != nil {
		t.Errorf("another subject's id was sent: %v", sent)
	}
}

func TestACommandWithNoSubjectParameterActsOnTheGrantsSubjectAlone(t *testing.T) {
	var sent map[string]any
	c := applyConnector(t, `{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_from_grant":true,"rename":{"channel":"channel"}}},"entities":{}}`, &sent)
	if !applied(t, c.Apply(t.Context(), applyOf(map[string]string{"channel": "x"}))) || sent["params"].(map[string]any)["subject"] != "T1" {
		t.Fatalf("not applied with subject T1: %v", sent)
	}
}

func TestAListedParameterIsLowercasedForTheTarget(t *testing.T) {
	var sent map[string]any
	c := applyConnector(t, `{"kinds":{"x.thing":"t"},"commands":{"make":{"kind":"x.thing","target_command":"x.cap.make","subject_from_grant":true,"rename":{"channel":"channel","value":"value"},"lower":["channel"]}},"entities":{}}`, &sent)
	if !applied(t, c.Apply(t.Context(), applyOf(map[string]string{"channel": "EMAIL", "value": "Keep.Case@example.invalid"}))) {
		t.Fatal("not applied")
	}
	p := sent["params"].(map[string]any)
	if p["channel"] != "email" || p["value"] != "Keep.Case@example.invalid" {
		t.Fatalf("channel lowercased and value untouched expected: %v", p)
	}
}

func TestACommandNamesItsSubjectOneWayOnly(t *testing.T) {
	read := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(read, []byte("r"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, cmd := range map[string]string{"neither": `{"kind":"x.thing","target_command":"x"}`, "both": `{"kind":"x.thing","target_command":"x","subject_param":"r","subject_from_grant":true}`} {
		b, err := native.ParseBinding([]byte(`{"kinds":{"x.thing":"t"},"commands":{"make":` + cmd + `},"entities":{}}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := native.New(effTenant, b, map[string]native.Target{"t": {BaseURL: "http://127.0.0.1:1", ReadTokenFile: read, HTTP: http.DefaultClient}}); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}
