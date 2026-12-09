package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/store"
	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/testpg"
)

// SYNTHETIC. REQ-ENV-012 (reachable read-only by the runtime; labelled SYNTHETIC; own credentials), REQ-ENV-011 (control from outside, bench listener only),
// INV-22 (the truth view and the control are the benchmark's alone).

const (
	readCred  = "SYNTHETIC-read-credential"
	benchCred = "SYNTHETIC-bench-credential"
	tenant    = "ten_synthetic01"
	start     = "2026-10-01T09:40:00Z"
)

func servers(t *testing.T) (run, bench *httptest.Server) {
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
	run, bench = httptest.NewServer(New(st, readCred, tenant)), httptest.NewServer(NewBench(st, benchCred))
	t.Cleanup(run.Close)
	t.Cleanup(bench.Close)
	return
}

func call(t *testing.T, method, url, cred, body string) (int, http.Header, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return resp.StatusCode, resp.Header, out
}

func TestTheRuntimeReadsATransferAndEveryResponseIsLabelledSynthetic(t *testing.T) {
	run, _ := servers(t)
	code, h, out := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-3001?tenant_id="+tenant, readCred, "")
	if code != 200 || h.Get("X-Mock-Destination-Synthetic") != "true" || out["operation"] != "read_state" || out["kind"] != "response" {
		t.Fatalf("%d %v %v", code, h, out)
	}
	facts, _ := out["state"].(map[string]any)
	if facts["status"] != "NOT_RECEIVED" || out["as_of"] != start {
		t.Fatalf("%v", out)
	}
	if arr, ok := out["corrections"].([]any); !ok || len(arr) != 0 {
		t.Fatalf("the rail holds no Noema corrections: %v", out["corrections"])
	}
	if code, _, _ := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-9999?tenant_id="+tenant, readCred, ""); code != 404 {
		t.Fatalf("unknown transfer: %d", code)
	}
}

func TestTheRuntimeSeesTheEventFeedWithSequenceMetadata(t *testing.T) {
	run, _ := servers(t)
	code, _, out := call(t, "GET", run.URL+"/v1/events/TX-3001?tenant_id="+tenant, readCred, "")
	evs, _ := out["events"].([]any)
	if code != 200 || len(evs) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	e, _ := evs[0].(map[string]any)
	for _, k := range []string{"event_id", "kind", "status", "effective_at", "visible_at", "delivery_seq"} {
		if _, ok := e[k]; !ok {
			t.Fatalf("event lacks %s: %v", k, e)
		}
	}
}

func TestTheRuntimeCredentialIsReadOnlyAndOpensNoControl(t *testing.T) {
	run, bench := servers(t)
	if code, _, _ := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-3001", "", ""); code != 401 {
		t.Fatalf("no credential: %d", code)
	}
	if code, _, _ := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-3001", benchCred, ""); code != 401 {
		t.Fatalf("the bench credential opened a runtime route: %d", code)
	}
	for _, c := range [][2]string{{"POST", "/v1/apply"}, {"POST", "/control/v1/events"}, {"POST", "/control/v1/clock"}, {"GET", "/truth/v1/state"}} {
		if code, _, _ := call(t, c[0], run.URL+c[1], readCred, "{}"); code != 404 {
			t.Fatalf("the runtime listener served %s %s: %d", c[0], c[1], code)
		}
	}
	for _, c := range [][2]string{{"POST", "/control/v1/events"}, {"POST", "/control/v1/clock"}, {"GET", "/truth/v1/state"}} {
		p := c[1]
		if code, _, _ := call(t, c[0], bench.URL+p, readCred, "{}"); code != 401 {
			t.Fatalf("the read credential opened the bench route %s: %d", p, code)
		}
	}
	if code, _, _ := call(t, "GET", bench.URL+"/v1/records/mock-destination.transfer:TX-3001", benchCred, ""); code != 404 {
		t.Fatalf("the bench listener serves no runtime route: %d", code)
	}
}

func TestTheControlDrivesALateSettlementThatTheRuntimeThenReads(t *testing.T) {
	run, bench := servers(t)
	ev := `{"ref":"TX-3001","event_id":"ev-1","kind":"STATUS","status":"RECEIVED","effective_at":"2026-10-01T09:41:00Z","visible_at":"2026-10-01T10:30:00Z"}`
	if code, _, _ := call(t, "POST", bench.URL+"/control/v1/events", benchCred, ev); code != 200 {
		t.Fatalf("add event: %d", code)
	}
	_, _, before := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-3001?tenant_id="+tenant, readCred, "")
	if f, _ := before["state"].(map[string]any); f["status"] != "NOT_RECEIVED" {
		t.Fatalf("%v", before)
	}
	if code, _, out := call(t, "POST", bench.URL+"/control/v1/clock", benchCred, `{"advance_seconds":3000}`); code != 200 || out["now"] != "2026-10-01T10:30:00Z" {
		t.Fatalf("advance: %d %v", code, out)
	}
	_, _, after := call(t, "GET", run.URL+"/v1/records/mock-destination.transfer:TX-3001?tenant_id="+tenant, readCred, "")
	if f, _ := after["state"].(map[string]any); f["status"] != "RECEIVED" || f["final"] != true {
		t.Fatalf("%v", after)
	}
}

func TestTheControlRefusesAMalformedOrUnknownRequest(t *testing.T) {
	_, bench := servers(t)
	for _, b := range []string{`{`, `{"ref":"TX-3001"}`, `{"ref":"TX-3001","event_id":"e","kind":"STATUS","status":"RECEIVED","effective_at":"2026-10-01T09:41:00Z","visible_at":"2026-10-01T09:41:00Z","extra":1}`} {
		if code, _, _ := call(t, "POST", bench.URL+"/control/v1/events", benchCred, b); code != 400 {
			t.Fatalf("%q: %d", b, code)
		}
	}
	if code, _, _ := call(t, "POST", bench.URL+"/control/v1/clock", benchCred, `{"advance_seconds":-5}`); code != 400 {
		t.Fatalf("negative advance: %d", code)
	}
}

func TestTheBenchViewShowsEverything(t *testing.T) {
	_, bench := servers(t)
	code, h, out := call(t, "GET", bench.URL+"/truth/v1/state", benchCred, "")
	if code != 200 || h.Get("X-Mock-Destination-Synthetic") != "true" || out["clock"] != start {
		t.Fatalf("%d %v", code, out)
	}
}

// A930: read_state names its tenant; the rail serves one configured tenant and gives another nothing (REQ-SEC-004).
func TestAReadNeedsTheTenantTheServiceServes(t *testing.T) {
	run, _ := servers(t)
	base := run.URL + "/v1/records/mock-destination.transfer:TX-3001"
	for path, want := range map[string]int{
		base:                            400,
		base + "?tenant_id=nonsense":    400,
		base + "?tenant_id=ten_other01": 403,
		base + "?tenant_id=" + tenant:   200,
	} {
		if code, _, out := call(t, "GET", path, readCred, ""); code != want || (want != 200 && out["state"] != nil) {
			t.Fatalf("%s: %d %v, want %d", path, code, out, want)
		}
	}
}

type countingBody struct {
	io.Reader
	left *int
}

func (b countingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	*b.left -= n
	return n, err
}

func (countingBody) Close() error { return nil }

// An answer that leaves the request body unread can reset the connection before the client reads it (seen on Windows, noema#1199): the handler reads it first.
func TestAnAnswerNeverLeavesTheRequestBodyUnread(t *testing.T) {
	st, err := store.Open(context.Background(), testpg.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	h := New(st, readCred, tenant)
	for _, path := range []string{"/v1/apply", "/v1/nothing", "/v1/records/mock-destination.transfer:TX-3001"} {
		left := 2000
		req := httptest.NewRequest("POST", path, nil)
		req.Body = countingBody{strings.NewReader(strings.Repeat("x", left)), &left}
		req.Header.Set("Authorization", "Bearer "+readCred)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if left != 0 {
			t.Fatalf("%s: %d bytes of the request body were left unread", path, left)
		}
	}
}

// A1043: the event feed names its tenant; another tenant's request looks like a missing resource (REQ-SEC-004).
func TestTheEventFeedNeedsTheTenantTheServiceServes(t *testing.T) {
	run, _ := servers(t)
	base := run.URL + "/v1/events/TX-3001"
	for path, want := range map[string]int{
		base:                            400,
		base + "?tenant_id=nonsense":    400,
		base + "?tenant_id=ten_other01": 404,
		base + "?tenant_id=" + tenant:   200,
	} {
		if code, _, out := call(t, "GET", path, readCred, ""); code != want || (want != 200 && out["events"] != nil) {
			t.Fatalf("%s: %d %v, want %d", path, code, out, want)
		}
	}
}
