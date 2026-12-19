package acctprofile_test

// SYNTHETIC. A1117 (ENV-23): the profile evidence source of the acct pack, over the synthetic record system, so a contact update can be evaluated. REQ-ENV-009; INV-19, INV-38, AGENT-25.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/acctprofile"
	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func source(t *testing.T, facts map[string]any, methods *[]string) *native.Connector {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*methods = append(*methods, r.Method)
		w.Header().Set("X-Mock-Customer-Synthetic", "true")
		_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": "1.0", "operation": "read_state", "kind": "response", "as_of": "2026-12-11T09:00:00Z", "version_token": "v1", "state": facts, "corrections": []any{}})
	}))
	t.Cleanup(s.Close)
	token := filepath.Join(t.TempDir(), "read")
	if err := os.WriteFile(token, []byte("SYNTHETIC-read"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := acctprofile.New("ten_synthetic01", native.Target{BaseURL: s.URL, ReadTokenFile: token, HTTP: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAProfileCarriesTheFieldsThePackDeclaresAndNothingElse(t *testing.T) {
	var methods []string
	c := source(t, map[string]any{"status": "ACTIVE", "contact_updated": "YES", "current_channel_kind": "PHONE", "email": "two@example.invalid", "phone": "+0000000002"}, &methods)
	got, err := c.Read(context.Background(), "ten_synthetic01", "profile", "acct.customer:CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"id": "acct.customer:CUS-2001", "status": "ACTIVE", "contact_updated": "YES", "current_channel_kind": "PHONE"}} // no contact value leaves the source
	if !reflect.DeepEqual(got.Rows, want) || !got.Synthetic {
		t.Fatalf("rows %v", got.Rows)
	}
}

// A1364: whether the pending contact is verified is read, as a word, and never the contact itself or its hash.
func TestTheVerificationOfThePendingContactIsReadAndTheContactIsNot(t *testing.T) {
	var methods []string
	c := source(t, map[string]any{"status": "ACTIVE", "contact_updated": "NO", "new_contact_verified": "YES", "pending_value": "x@example.invalid", "pending_contact_hash": "abc"}, &methods)
	got, err := c.Read(context.Background(), "ten_synthetic01", "profile", "acct.customer:CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	if want := []map[string]any{{"id": "acct.customer:CUS-2001", "status": "ACTIVE", "contact_updated": "NO", "new_contact_verified": "YES"}}; !reflect.DeepEqual(got.Rows, want) {
		t.Fatalf("rows %v", got.Rows)
	}
}

func TestAStatusTheSourceDoesNotDeclareIsLeftUnset(t *testing.T) {
	var methods []string
	c := source(t, map[string]any{"status": "CLOSED"}, &methods)
	got, err := c.Read(context.Background(), "ten_synthetic01", "profile", "acct.customer:CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	if want := []map[string]any{{"id": "acct.customer:CUS-2001"}}; !reflect.DeepEqual(got.Rows, want) {
		t.Fatalf("rows %v", got.Rows)
	}
}

func TestTheProfileSourceWritesNothing(t *testing.T) {
	var methods []string
	c := source(t, map[string]any{}, &methods)
	req := contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: "ten_synthetic01", SubjectRef: "acct.customer:CUS-2001", Command: "acct.cap.update_contact_channel"}
	var out map[string]any
	if err := json.Unmarshal(c.Apply(context.Background(), req), &out); err != nil {
		t.Fatal(err)
	}
	if out["result"] != "REFUSED" || len(methods) != 0 {
		t.Fatalf("answer %v, %v sent", out, methods)
	}
}
