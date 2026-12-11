package gwsyn_test

// SYNTHETIC. A1117 (ENV-23): the gwsyn connector and its read source over two native action-connector.v1 targets, so that hold and record intents have evidence to be verified against.
// REQ-CAP-007, REQ-ENV-009; INV-12, INV-19, INV-37, INV-38, AGENT-25. The targets here are test servers that answer as mock_ledger and mock_customer do.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/gwsyn"
	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const (
	tenant = "ten_synthetic01"
	key    = "idk_v1_" + "ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

type fake struct {
	mu        sync.Mutex
	facts     map[string]any
	corr      []map[string]any
	unlabeled bool
	status    int // non-zero: every request answers it
	auth      []string
	applied   []map[string]any
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Method+" "+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !f.unlabeled {
		w.Header().Set("X-Mock-Ledger-Synthetic", "true")
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	env := func(op string, extra map[string]any) {
		extra["schema_version"], extra["operation"], extra["kind"] = "1.0", op, "response"
		_ = json.NewEncoder(w).Encode(extra)
	}
	switch {
	case strings.HasPrefix(r.URL.Path, "/v1/records/"):
		env("read_state", map[string]any{"as_of": "2026-12-11T09:00:00Z", "version_token": "v1", "state": f.facts, "corrections": append([]map[string]any{}, f.corr...)})
	case strings.HasPrefix(r.URL.Path, "/v1/effects/"):
		env("find_effect", map[string]any{"result": "ABSENT_AUTHORITATIVE", "as_of": "2026-12-11T09:00:00Z"})
	case r.URL.Path == "/v1/apply":
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		f.applied = append(f.applied, body)
		env("apply", map[string]any{"result": "APPLIED", "effect": map[string]any{"effect_ref": "eff_1", "command": body["command"], "applied_at": "2026-12-11T09:00:01Z"}})
	default:
		w.WriteHeader(404)
	}
}

type world struct {
	ledger, records *fake
	c               *native.Connector
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{ledger: &fake{facts: map[string]any{"status": "FAILED", "amount_minor": 500}}, records: &fake{facts: map[string]any{"contact_updated": "NO", "verified_email": "verified.one@example.invalid"}}}
	dir := t.TempDir()
	token := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("SYNTHETIC-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	target := func(h http.Handler, name string) native.Target {
		s := httptest.NewServer(h)
		t.Cleanup(s.Close)
		return native.Target{BaseURL: s.URL, ReadTokenFile: token(name + "-read"), WriteTokenFile: token(name + "-write"), HTTP: s.Client()}
	}
	c, err := gwsyn.New(tenant, target(w.ledger, "ledger"), target(w.records, "records"))
	if err != nil {
		t.Fatal(err)
	}
	w.c = c
	return w
}

func (w *world) rows(t *testing.T, entity, ref string) []map[string]any {
	t.Helper()
	got, err := w.c.Read(context.Background(), tenant, entity, ref)
	if err != nil {
		t.Fatalf("read %s: %v", entity, err)
	}
	if !got.Synthetic || !strings.HasPrefix(got.RawHash, "sha256:") {
		t.Fatalf("the answer is labelled and hashed: %+v", got)
	}
	return got.Rows
}

func want(t *testing.T, got, expected []map[string]any) {
	t.Helper()
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("rows %v, want %v", got, expected)
	}
}

func TestAHoldIsReadOnlyWhenTheTargetHoldsOne(t *testing.T) {
	w := newWorld(t)
	want(t, w.rows(t, "hold", "gwsyn.entry:E1"), []map[string]any{})
	w.ledger.facts["hold"] = true
	want(t, w.rows(t, "hold", "gwsyn.entry:E1"), []map[string]any{{"subject": "gwsyn.entry:E1", "status": "ACTIVE"}})
}

func TestARecordSaysWhetherItsChannelWasUpdatedAndAnUnknownValueIsLeftUnset(t *testing.T) {
	w := newWorld(t)
	want(t, w.rows(t, "record", "gwsyn.record:R1"), []map[string]any{{"id": "gwsyn.record:R1", "channel_updated": "NO"}})
	w.records.facts["contact_updated"] = "YES"
	want(t, w.rows(t, "record", "gwsyn.record:R1"), []map[string]any{{"id": "gwsyn.record:R1", "channel_updated": "YES"}})
	w.records.facts["contact_updated"] = "MAYBE" // INV-19: not a value the source declares
	want(t, w.rows(t, "record", "gwsyn.record:R1"), []map[string]any{{"id": "gwsyn.record:R1"}})
}

func TestAnEntryIsReadWithTheEntriesThatCorrectIt(t *testing.T) {
	w := newWorld(t)
	w.ledger.corr = []map[string]any{{"idempotency_key": key, "command": "fin.cap.reverse_failed_debit", "applied_at": "2026-12-11T09:00:00Z"},
		{"idempotency_key": key, "command": "fin.cap.place_dispute_hold", "applied_at": "2026-12-11T09:00:00Z"}} // a hold corrects nothing
	want(t, w.rows(t, "entry", "gwsyn.entry:E1"), []map[string]any{{"id": "gwsyn.entry:E1", "status": "FAILED"}, {"id": key, "corrects": "gwsyn.entry:E1", "status": "APPLIED"}})
}

func apply(t *testing.T, w *world, command, ref string, params map[string]any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": tenant, "subject_ref": ref, "command": command, "idempotency_key": key,
		"expected_version": "v1", "slot_key": "gwsyn.slot:E1", "params": params})
	var req contracts.ActionConnectorV1ApplyRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(w.c.Apply(context.Background(), req), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAHoldIsPlacedUnderTheTargetsCommandAndAnsweredUnderThePacks(t *testing.T) {
	w := newWorld(t)
	out := apply(t, w, "gwsyn.cap.place_hold", "gwsyn.entry:E1", map[string]any{"original_ref": "E1"})
	if out["result"] != "APPLIED" || out["effect"].(map[string]any)["command"] != "gwsyn.cap.place_hold" {
		t.Fatalf("answer %v", out)
	}
	sent := w.ledger.applied[0]
	if sent["command"] != "fin.cap.place_dispute_hold" || !reflect.DeepEqual(sent["params"], map[string]any{"subject": "E1"}) {
		t.Fatalf("sent %v", sent)
	}
	if got := w.ledger.auth[len(w.ledger.auth)-1]; got != "POST SYNTHETIC-ledger-write" {
		t.Fatalf("the write used %q", got)
	}
}

func TestAReversalCarriesItsQuantity(t *testing.T) {
	w := newWorld(t)
	apply(t, w, "gwsyn.cap.reverse_failed_entry", "gwsyn.entry:E1", map[string]any{"original_ref": "E1", "quantity": 500})
	if sent := w.ledger.applied[0]; sent["command"] != "fin.cap.reverse_failed_debit" || !reflect.DeepEqual(sent["params"], map[string]any{"subject": "E1", "amount_minor": float64(500)}) {
		t.Fatalf("sent %v", sent)
	}
}

func TestAChannelUpdateSendsTheValueTheRecordSystemVerified(t *testing.T) {
	w := newWorld(t)
	out := apply(t, w, "gwsyn.cap.update_channel", "gwsyn.record:R1", map[string]any{"record_ref": "R1", "value_ref": "email", "expected_version": 1})
	if out["result"] != "APPLIED" {
		t.Fatalf("answer %v", out)
	}
	if sent := w.records.applied[0]; !reflect.DeepEqual(sent["params"], map[string]any{"subject": "R1", "channel": "email", "value": "verified.one@example.invalid"}) {
		t.Fatalf("sent %v", sent)
	}
	out = apply(t, w, "gwsyn.cap.update_channel", "gwsyn.record:R1", map[string]any{"record_ref": "R1", "value_ref": "phone", "expected_version": 1}) // nothing verified for it
	if out["result"] != "REFUSED" || len(w.records.applied) != 1 {
		t.Fatalf("an unverified value: %v, %d sent", out, len(w.records.applied))
	}
}

func TestNothingIsSentForAParameterOrCommandTheBindingDoesNotHold(t *testing.T) {
	for name, c := range map[string]struct {
		command, ref string
		params       map[string]any
		code         string
	}{
		"another subject":       {"gwsyn.cap.place_hold", "gwsyn.entry:E1", map[string]any{"original_ref": "E2"}, "SUBJECT_MISMATCH"},
		"no subject":            {"gwsyn.cap.place_hold", "gwsyn.entry:E1", map[string]any{}, "SUBJECT_MISMATCH"},
		"an extra parameter":    {"gwsyn.cap.place_hold", "gwsyn.entry:E1", map[string]any{"original_ref": "E1", "note": "x"}, "PARAMETER_INVALID"},
		"the prohibited one":    {"gwsyn.cap.release_hold", "gwsyn.entry:E1", map[string]any{"original_ref": "E1"}, "UNKNOWN_COMMAND"},
		"another kind of thing": {"gwsyn.cap.place_hold", "gwsyn.record:E1", map[string]any{"original_ref": "E1"}, "SUBJECT_MISMATCH"},
	} {
		w := newWorld(t)
		out := apply(t, w, c.command, c.ref, c.params)
		if out["result"] != "REFUSED" || out["code"] != c.code || len(w.ledger.applied)+len(w.records.applied) != 0 {
			t.Errorf("%s: %v", name, out)
		}
	}
}

// INV-37, INV-38: a read uses the read credential only, and a target that does not answer is unknown, never absent and never applied.
func TestAReadNeverUsesTheWriteCredentialAndSilenceIsUnknown(t *testing.T) {
	w := newWorld(t)
	w.rows(t, "hold", "gwsyn.entry:E1")
	for _, a := range w.ledger.auth {
		if a != "GET SYNTHETIC-ledger-read" {
			t.Fatalf("a read used %q", a)
		}
	}
	w.ledger.status = 503
	if out := apply(t, w, "gwsyn.cap.place_hold", "gwsyn.entry:E1", map[string]any{"original_ref": "E1"}); out["result"] != "TRANSPORT_UNKNOWN" {
		t.Fatalf("apply on a failing target: %v", out)
	}
	found := w.c.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: tenant, SubjectRef: "gwsyn.entry:E1", IdempotencyKey: key})
	if !strings.Contains(string(found), "NOT_YET_KNOWN") {
		t.Fatalf("find on a failing target: %s", found)
	}
	if _, err := w.c.Read(context.Background(), tenant, "hold", "gwsyn.entry:E1"); err == nil {
		t.Fatal("a failing target gave rows")
	}
}

// AGENT-25: data that is not labelled synthetic is not evidence; and the connector serves one tenant (INV-11).
func TestUnlabelledDataAndAnotherTenantAreRefused(t *testing.T) {
	w := newWorld(t)
	w.records.unlabeled = true
	if _, err := w.c.Read(context.Background(), tenant, "record", "gwsyn.record:R1"); err == nil {
		t.Fatal("unlabelled data was read")
	}
	if _, err := w.c.Read(context.Background(), "ten_other", "hold", "gwsyn.entry:E1"); err == nil || len(w.ledger.auth) != 0 {
		t.Fatalf("another tenant: %v, %d calls", err, len(w.ledger.auth))
	}
}
