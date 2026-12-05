package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/reference_target/internal/store"
)

// SYNTHETIC. REQ-ENV-009 (own read and write credentials, labelled SYNTHETIC), REQ-CAP-007 (the Action Connector contract), INV-37, INV-38.

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

const (
	readCred  = "SYNTHETIC-read-credential"
	writeCred = "SYNTHETIC-write-credential"
	key       = "idk_v1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func newServer() *httptest.Server {
	st := store.New(&clock{t: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}, map[string]map[string]any{"R-1": {"status": "OPEN"}})
	return httptest.NewServer(New(st, readCred, writeCred))
}

func do(t *testing.T, ts *httptest.Server, method, path, cred, body string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, resp.Header
}

const applyBody = `{"schema_version":"1.0","operation":"apply","direction":"REQUEST","command":"ref.cap.set_attribute","params":{"subject":"R-1","name":"status","value":"CLOSED"},"idempotency_key":"` + key + `","expected_version":"v1","slot_key":"ref.attr:R-1"}`

func TestTheTwoCredentialsAreSeparate(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	if c, _, _ := do(t, ts, "GET", "/v1/records/ref.record:R-1", "", ""); c != 401 {
		t.Fatalf("no credential: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/records/ref.record:R-1", writeCred, ""); c != 403 {
		t.Fatalf("write credential on a read route: %d", c)
	}
	if c, _, _ := do(t, ts, "POST", "/v1/apply", readCred, applyBody); c != 403 {
		t.Fatalf("read credential on apply: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/records/ref.record:R-1", "wrong", ""); c != 401 {
		t.Fatalf("wrong credential: %d", c)
	}
}

func TestEveryResponseIsLabelledSynthetic(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	for _, p := range [][2]string{{"GET", "/healthz"}, {"GET", "/v1/describe"}, {"GET", "/v1/nothing"}} {
		_, _, h := do(t, ts, p[0], p[1], readCred, "")
		if h.Get("X-Reference-Target-Synthetic") != "true" {
			t.Fatalf("%s %s: no label", p[0], p[1])
		}
	}
}

func TestReadStateIsAContractResponse(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	c, b, _ := do(t, ts, "GET", "/v1/records/ref.record:R-1", readCred, "")
	if c != 200 || b["operation"] != "read_state" || b["direction"] != "RESPONSE" || b["schema_version"] != "1.0" || b["version_token"] != "v1" || b["as_of"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/records/ref.record:R-404", readCred, ""); c != 404 {
		t.Fatalf("unknown subject: %d", c)
	}
}

func TestApplyThenFindEffectOverHTTP(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	c, b, _ := do(t, ts, "GET", "/v1/effects/"+key, readCred, "")
	if c != 200 || b["result"] != "ABSENT_AUTHORITATIVE" || b["as_of"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody)
	if c != 200 || b["result"] != "APPLIED" || b["operation"] != "apply" || b["direction"] != "RESPONSE" {
		t.Fatalf("%d %v", c, b)
	}
	c, b, _ = do(t, ts, "GET", "/v1/effects/"+key, readCred, "")
	if c != 200 || b["result"] != "FOUND" || b["effect"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody)
	if c != 200 || b["result"] != "DUPLICATE" {
		t.Fatalf("%d %v", c, b)
	}
}

func TestApplyRefusesAnythingTheContractRefuses(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	for name, body := range map[string]string{
		"unknown member":    strings.Replace(applyBody, `"slot_key"`, `"retries":3,"slot_key"`, 1),
		"wrong direction":   strings.Replace(applyBody, `"REQUEST"`, `"RESPONSE"`, 1),
		"wrong operation":   strings.Replace(applyBody, `"apply"`, `"describe"`, 1),
		"missing slot key":  strings.Replace(applyBody, `,"slot_key":"ref.attr:R-1"`, ``, 1),
		"not json":          `{`,
		"version two":       strings.Replace(applyBody, `"1.0"`, `"2.0"`, 1),
		"key not idk form":  strings.Replace(applyBody, key, "k-1", 1),
		"trailing document": applyBody + applyBody,
	} {
		if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, body); c != 400 {
			t.Fatalf("%s: %d", name, c)
		}
	}
}

func TestDescribeDeclaresEveryGuaranteeAndNoMoneyCommand(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	c, b, _ := do(t, ts, "GET", "/v1/describe", readCred, "")
	if c != 200 || b["operation"] != "describe" {
		t.Fatalf("%d %v", c, b)
	}
	for _, m := range []string{"commands", "atomic", "deduplication", "in_flight_horizon_seconds", "status_read", "uniqueness_rule", "other_writers", "finality", "time_semantics"} {
		if _, ok := b[m]; !ok {
			t.Fatalf("describe lacks %s", m)
		}
	}
	if cmds, _ := b["commands"].([]any); len(cmds) != 2 {
		t.Fatalf("commands: %v", b["commands"])
	}
}

func TestAnUnknownRouteAndMethodAreJSONNotFound(t *testing.T) {
	ts := newServer()
	defer ts.Close()
	if c, b, _ := do(t, ts, "DELETE", "/v1/records/ref.record:R-1", writeCred, ""); c != 404 || b["error"] == nil {
		t.Fatalf("%d %v", c, b)
	}
}
