package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
	"github.com/Noemai-org/noema/synthetic/mock_record/internal/testpg"
)

// SYNTHETIC. REQ-ENV-013 (own read and write credentials, labelled SYNTHETIC), REQ-CAP-007, INV-22 (the truth view is the benchmark's alone).

const (
	readCred  = "SYNTHETIC-read-credential"
	writeCred = "SYNTHETIC-write-credential"
	benchCred = "SYNTHETIC-bench-credential"
	key       = "idk_v1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	ref       = "tel.bundle:BND-3001"
)

func newServer(t *testing.T) (*httptest.Server, *httptest.Server) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, testpg.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	f := NewFaults(st)
	a, b := httptest.NewServer(New(st, readCred, writeCred, "ten_synthetic01", f)), httptest.NewServer(NewTruth(st, benchCred, f))
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	return a, b
}

func do(t *testing.T, ts *httptest.Server, method, path, cred, body string) (int, map[string]any, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out) // a body that is not JSON leaves out nil, which every caller that reads it rejects
	return resp.StatusCode, out, resp.Header
}

// effectPath is find_effect: the key, and the subject the grant names (A886).
func effectPath(k, subjectRef string) string {
	return "/v1/effects/" + k + "?subject_ref=" + subjectRef
}

func applyBody() string {
	b, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": "ten_synthetic01", "subject_ref": ref, "command": "tel.cap.recredit_bundle_charge",
		"params": map[string]any{"subject": "BND-3001", "amount_minor": 150000, "currency": "NGN"}, "idempotency_key": key, "expected_version": "v1", "slot_key": ref})
	return string(b)
}

func TestTheTwoRuntimeCredentialsOpenDifferentRoutes(t *testing.T) {
	ts, _ := newServer(t)
	for _, path := range []string{"/v1/records/" + ref, effectPath(key, ref), "/v1/describe"} {
		for cred, want := range map[string]int{"": 401, "wrong": 401, benchCred: 401, writeCred: 401, readCred: 200} {
			if c, _, _ := do(t, ts, "GET", path, cred, ""); c != want {
				t.Fatalf("%s with %q: %d, want %d", path, cred, c, want)
			}
		}
	}
	for cred, want := range map[string]int{"": 401, "wrong": 401, benchCred: 401, readCred: 401} {
		if c, _, _ := do(t, ts, "POST", "/v1/apply", cred, applyBody()); c != want {
			t.Fatalf("apply with %q: %d, want %d", cred, c, want)
		}
	}
	if _, b, _ := do(t, ts, "GET", "/v1/records/"+ref, readCred, ""); b["version_token"] != "v1" {
		t.Fatalf("a refused apply changed state: %v", b)
	}
}

func TestTheTruthViewOpensOnlyForTheBenchCredentialAndNotOnTheRuntimeListener(t *testing.T) {
	ts, truth := newServer(t)
	for _, cred := range []string{"", readCred, writeCred, "wrong"} {
		if c, _, _ := do(t, truth, "GET", "/truth/v1/state", cred, ""); c != 401 {
			t.Fatalf("%q opened the truth view: %d", cred, c)
		}
	}
	if c, b, _ := do(t, truth, "GET", "/truth/v1/state", benchCred, ""); c != 200 || b["records"] == nil || b["effects"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "GET", "/truth/v1/state", cred, ""); c != 404 {
			t.Fatalf("the runtime listener serves the truth view: %d", c)
		}
		for _, p := range []string{"/v1/describe", "/v1/records/" + ref, "/v1/apply"} {
			if c, _, _ := do(t, truth, "GET", p, cred, ""); c != 404 {
				t.Fatalf("the truth listener serves %s: %d", p, c)
			}
		}
	}
}

func TestEveryResponseIsLabelledSynthetic(t *testing.T) {
	ts, truth := newServer(t)
	for _, s := range []*httptest.Server{ts, truth} {
		for _, p := range []string{"/healthz", "/v1/describe", "/v1/nothing"} {
			if _, _, h := do(t, s, "GET", p, readCred, ""); h.Get("X-Mock-Record-Synthetic") != "true" {
				t.Fatalf("%s: no label", p)
			}
		}
	}
}

func TestApplyThenFindEffectOverHTTP(t *testing.T) {
	ts, _ := newServer(t)
	c, b, _ := do(t, ts, "GET", effectPath(key, ref), readCred, "")
	if c != 200 || b["result"] != "ABSENT_AUTHORITATIVE" || b["as_of"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "APPLIED" || b["effect"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "GET", effectPath(key, ref), readCred, ""); c != 200 || b["result"] != "FOUND" || b["effect"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "DUPLICATE" || b["existing"] == nil {
		t.Fatalf("%d %v", c, b)
	}
}

func TestAMalformedRequestIsRefusedAndWritesNothing(t *testing.T) {
	ts, _ := newServer(t)
	ok := applyBody()
	for name, body := range map[string]string{
		"unknown member":    strings.Replace(ok, `"slot_key"`, `"retries":3,"slot_key"`, 1),
		"wrong kind":        strings.Replace(ok, `"request"`, `"response"`, 1),
		"no tenant":         strings.Replace(ok, `,"tenant_id":"ten_synthetic01"`, ``, 1),
		"wrong operation":   strings.Replace(ok, `"apply"`, `"describe"`, 1),
		"version two":       strings.Replace(ok, `"1.0"`, `"2.0"`, 1),
		"key not idk form":  strings.Replace(ok, key, "k-1", 1),
		"float money":       strings.Replace(ok, `150000`, `1500.5`, 1),
		"nested parameter":  strings.Replace(ok, `150000`, `{"v":1}`, 1),
		"trailing document": ok + ok,
		"too large":         ok + strings.Repeat(" ", 17*1024),
		"not json":          `{`,
	} {
		if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, body); c != 400 {
			t.Fatalf("%s: %d", name, c)
		}
	}
	if _, b, _ := do(t, ts, "GET", effectPath(key, ref), readCred, ""); b["result"] != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("%v", b)
	}
	for _, p := range []string{"/v1/effects/k-1", "/v1/records/BND-3001", "/v1/records/tel.bundle:"} {
		if c, _, _ := do(t, ts, "GET", p, readCred, ""); c != 400 {
			t.Fatalf("%s: %d", p, c)
		}
	}
	for _, p := range []string{"/v1/records/fin.bundle:BND-3001", "/v1/records/tel.subscriber:BND-3001"} {
		if c, _, _ := do(t, ts, "GET", p, readCred, ""); c != 404 {
			t.Fatalf("%s: %d", p, c)
		}
	}
}

// The declaration the qualification kit reads (A864's status_read), and a horizon no shorter than a request can stay in flight.
func TestDescribeDeclaresEveryGuarantee(t *testing.T) {
	ts, _ := newServer(t)
	c, b, _ := do(t, ts, "GET", "/v1/describe", readCred, "")
	if c != 200 || b["operation"] != "describe" {
		t.Fatalf("%d %v", c, b)
	}
	if sr, _ := b["status_read"].(map[string]any); len(sr) != 1 || sr["consistency"] != "READ_YOUR_WRITES" {
		t.Fatalf("status_read: %v", b["status_read"])
	}
	cmds, _ := b["commands"].([]any)
	if len(cmds) != 1 {
		t.Fatalf("one governed write, got %v", cmds)
	}
	cmd, _ := cmds[0].(map[string]any)
	if cmd["command"] != "tel.cap.recredit_bundle_charge" || cmd["per_original_rule"] != "UNIQUE_KEY" || cmd["atomic"] != true {
		t.Fatalf("%v", cmd)
	}
	if got, _ := b["in_flight_horizon_seconds"].(float64); got < (ReadTimeout + RequestDeadline).Seconds() {
		t.Fatalf("horizon %v is shorter than a request can stay in flight, %v", got, (ReadTimeout + RequestDeadline).Seconds())
	}
}

// BD-08: there is no route that moves money, deletes or rewrites.
func TestNothingElseHasARoute(t *testing.T) {
	ts, _ := newServer(t)
	for _, p := range [][2]string{{"DELETE", "/v1/records/" + ref}, {"PUT", "/v1/records/" + ref}, {"POST", "/v1/transfers"}, {"GET", "/v1/apply"}, {"POST", effectPath(key, ref)}} {
		if c, b, _ := do(t, ts, p[0], p[1], writeCred, ""); c != 404 || b["error"] == nil {
			t.Fatalf("%v: %d %v", p, c, b)
		}
	}
}

// A958: apply for any tenant but the configured one is refused before the store.
func TestApplyForAnotherTenantIsRefusedAndWritesNothing(t *testing.T) {
	ts, bench := newServer(t)
	other := strings.Replace(applyBody(), "ten_synthetic01", "ten_synthetic02", 1)
	if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, other); c != 403 {
		t.Fatalf("another tenant: %d", c)
	}
	if _, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, ""); len(truth["effects"].([]any)) != 0 {
		t.Fatalf("it wrote: %v", truth)
	}
}
