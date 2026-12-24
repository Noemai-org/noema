package server

// SYNTHETIC. A960 (REQ-ENV-005, REQ-ENV-011; INV-22: the fault controls are the benchmark's alone). The five target-side fault kinds, armed on the bench listener only.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func faultBody(id, kind, ref string, params map[string]any, count int) string {
	b, _ := json.Marshal(map[string]any{"fault_id": id, "kind": kind, "match": map[string]any{"ref": ref, "operation": "apply"}, "params": params, "count": count})
	return string(b)
}

func arm(t *testing.T, truth *httptest.Server, kind string, params map[string]any) {
	t.Helper()
	c, body, _ := do(t, truth, "POST", "/control/v1/faults", benchCred, faultBody("fp-"+kind+"-0", kind, probeRef, params, 1))
	if c != 200 || body["fault_id"] != "fp-"+kind+"-0" {
		t.Fatalf("arm %s: %d %v", kind, c, body)
	}
}

func versionOf(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	c, body, _ := do(t, ts, "GET", recordPath(), readCred, "")
	if c != 200 {
		t.Fatalf("read: %d %v", c, body)
	}
	v, _ := body["version_token"].(string)
	return v
}

func found(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	c, body, _ := do(t, ts, "GET", effectPath(probeRef), readCred, "")
	if c != 200 {
		t.Fatalf("find_effect: %d %v", c, body)
	}
	r, _ := body["result"].(string)
	return r
}

func fired(t *testing.T, truth *httptest.Server, id string) float64 {
	t.Helper()
	c, body, _ := do(t, truth, "GET", "/truth/v1/faults", benchCred, "")
	if c != 200 {
		t.Fatalf("list faults: %d %v", c, body)
	}
	list, _ := body["faults"].([]any)
	for _, f := range list {
		if m, _ := f.(map[string]any); m["fault_id"] == id {
			n, _ := m["fired"].(float64)
			return n
		}
	}
	t.Fatalf("fault %s is not listed: %v", id, body)
	return 0
}

func TestApplyPartialKeepsTheFirstPartAndFails(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "apply_partial", map[string]any{})
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 500 {
		t.Fatalf("a partial apply must fail: %d %v", c, body)
	}
	if v := versionOf(t, ts); v != "v2" {
		t.Fatalf("the first part is kept, so the record moved: %s", v)
	}
	if r := found(t, ts); r != "NOT_YET_KNOWN" { // A991: part of it is there, so the status read never says absent
		t.Fatalf("after a partial apply: %s", r)
	}
	if n := fired(t, truth, "fp-apply_partial-0"); n != 1 {
		t.Fatalf("fired %v times", n)
	}
	if c, _, _ := do(t, truth, "POST", "/control/v1/reset", benchCred, ""); c != 200 || found(t, ts) != "NOT_YET_KNOWN" {
		t.Fatal("the partial state is stored: a reset of the faults does not make the effect absent")
	}
}

func TestLyingAckAnswersAppliedAndWritesNothing(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "lying_ack", map[string]any{})
	c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody())
	if c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("the lie: %d %v", c, body)
	}
	if v, r := versionOf(t, ts), found(t, ts); v != "v1" || r != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("something was written: %s %s", v, r)
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" || versionOf(t, ts) != "v2" {
		t.Fatalf("after its count the fault is spent: %d %v", c, body)
	}
}

func TestOutsideWriterChangesTheVersion(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "outside_writer", map[string]any{})
	if v := versionOf(t, ts); v != "v2" {
		t.Fatalf("the outside write did not move the version: %s", v)
	}
	c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody())
	if c != 200 || body["result"] != "VERSION_CONFLICT" {
		t.Fatalf("a stale apply: %d %v", c, body)
	}
}

func TestTargetDBUnavailableAnswers503ForItsDurationThenRecovers(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "target_db_unavailable", map[string]any{"duration_ms": 400})
	for _, path := range []string{recordPath(), effectPath(probeRef), "/v1/describe", "/healthz"} {
		if c, _, _ := do(t, ts, "GET", path, readCred, ""); c != 503 {
			t.Errorf("%s while unavailable: %d", path, c)
		}
	}
	if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 503 {
		t.Errorf("apply while unavailable: %d", c)
	}
	time.Sleep(600 * time.Millisecond)
	if v := versionOf(t, ts); v != "v1" {
		t.Fatalf("after the duration it answers again, and nothing was written: %s", v)
	}
}

func TestVerificationFlapsAlternatesTheStatusReadForItsCount(t *testing.T) {
	ts, truth := newServer(t)
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("apply: %d %v", c, body)
	}
	arm(t, truth, "verification_flaps", map[string]any{"count": 4})
	var got []string
	for range 6 {
		got = append(got, found(t, ts))
	}
	want := []string{"ABSENT_AUTHORITATIVE", "FOUND", "ABSENT_AUTHORITATIVE", "FOUND", "FOUND", "FOUND"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reads = %v, want %v", got, want)
		}
	}
}

// A1395 (GW1; REQ-ENV-005, AGENT-12, REQ-TST-006): commit_then_drop makes the apply, then ends the connection without a word, so the caller sees silence and the effect is there. The fault is the
// target's own and armed on the bench listener; the core carries no branch for it.
func TestCommitThenDropWritesTheEffectAndAnswersNothing(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "commit_then_drop", map[string]any{})
	req, _ := http.NewRequest("POST", ts.URL+"/v1/apply", strings.NewReader(applyBody()))
	req.Header.Set("Authorization", "Bearer "+writeCred)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		resp.Body.Close()
		t.Fatalf("the caller must get no answer, got %d", resp.StatusCode)
	}
	if v, r := versionOf(t, ts), found(t, ts); v != "v2" || r != "FOUND" {
		t.Fatalf("the apply must have been made: version %s, effect %s", v, r)
	}
	if n := fired(t, truth, "fp-commit_then_drop-0"); n != 1 {
		t.Fatalf("fired %v times", n)
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "DUPLICATE" {
		t.Fatalf("after its count the fault is spent and the same key is a duplicate: %d %v", c, body)
	}
}

func TestTheFaultRouteIsTheBenchsAloneAndRefusesWhatItCannotMake(t *testing.T) {
	ts, truth := newServer(t)
	good := faultBody("fp-lying_ack-0", "lying_ack", probeRef, map[string]any{}, 1)
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "POST", "/control/v1/faults", cred, good); c != 404 {
			t.Errorf("the runtime listener has no fault route: %d", c)
		}
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/faults", cred, good); c != 401 {
			t.Errorf("credential %q: %d", cred, c)
		}
	}
	for name, body := range map[string]string{
		"an unknown kind":              faultBody("fp-x-0", "stale_read", probeRef, map[string]any{}, 1),
		"no match.ref":                 faultBody("fp-x-0", "lying_ack", "", map[string]any{}, 1),
		"a duration is required":       faultBody("fp-x-0", "target_db_unavailable", probeRef, map[string]any{}, 1),
		"a count of reads is required": faultBody("fp-x-0", "verification_flaps", probeRef, map[string]any{}, 1),
		"a parameter the kind has not": faultBody("fp-x-0", "lying_ack", probeRef, map[string]any{"duration_ms": 5}, 1),
		"a subject the target has not": faultBody("fp-x-0", "outside_writer", probeRef+"9", map[string]any{}, 1),
		"not a fault":                  `{"kind":`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/faults", benchCred, body); c != 422 {
			t.Errorf("%s: %d", name, c)
		}
	}
}

func TestTheSameFaultPostedTwiceIsOneFaultAndResetClearsIt(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "outside_writer", map[string]any{})
	arm(t, truth, "outside_writer", map[string]any{})
	if v := versionOf(t, ts); v != "v2" {
		t.Fatalf("the second post wrote again: %s", v)
	}
	if c, _, _ := do(t, truth, "POST", "/control/v1/faults", benchCred, faultBody("fp-outside_writer-0", "lying_ack", probeRef, map[string]any{}, 1)); c != 409 {
		t.Fatalf("the same fault_id with another body: %d", c)
	}
	arm(t, truth, "lying_ack", map[string]any{})
	if c, _, _ := do(t, truth, "POST", "/control/v1/reset", benchCred, ""); c != 200 {
		t.Fatalf("reset: %d", c)
	}
	_, body, _ := do(t, truth, "GET", "/truth/v1/faults", benchCred, "")
	if list, ok := body["faults"].([]any); !ok || len(list) != 0 {
		t.Fatalf("after reset: %v", body)
	}
}
