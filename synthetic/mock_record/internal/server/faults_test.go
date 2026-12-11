package server

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// SYNTHETIC. A926, A937, A960 and IL's specification on noema#1198: `POST /control/v1/faults` on the bench listener with the bench credential, `GET /truth/v1/faults` with how often each fired,
// `POST /control/v1/reset`. The six proxy kinds, `stale_read` among them, are refused.

func body(id, kind, ref, params string) string {
	return fmt.Sprintf(`{"fault_id":%q,"kind":%q,"match":{"ref":%q,"operation":"apply"},"params":%s,"count":1}`, id, kind, ref, params)
}

func post(t *testing.T, bench *httptest.Server, kind, params string) {
	t.Helper()
	c, out, _ := do(t, bench, "POST", "/control/v1/faults", benchCred, body("fp-"+kind+"-0", kind, ref, params))
	if c != 200 || out["fault_id"] != "fp-"+kind+"-0" || len(out) != 1 {
		t.Fatalf("%s: %d %v", kind, c, out)
	}
}

// listed returns the armed faults as id -> times fired.
func listed(t *testing.T, bench *httptest.Server) map[string]float64 {
	t.Helper()
	c, out, _ := do(t, bench, "GET", "/truth/v1/faults", benchCred, "")
	if c != 200 {
		t.Fatalf("list: %d", c)
	}
	got := map[string]float64{}
	for _, f := range out["faults"].([]any) {
		m := f.(map[string]any)
		got[m["fault_id"].(string)] = m["fired"].(float64)
	}
	return got
}

func truthOf(t *testing.T, bench *httptest.Server) (effects int, record map[string]any) {
	t.Helper()
	_, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, "")
	return len(truth["effects"].([]any)), truth["records"].(map[string]any)["BND-3001"].(map[string]any)
}

func TestTheControlRoutesTakeTheBenchCredentialOnly(t *testing.T) {
	run, bench := newServer(t)
	b := body("fp-1", "lying_ack", ref, "{}")
	for _, route := range []struct{ method, path, body string }{{"POST", "/control/v1/faults", b}, {"GET", "/truth/v1/faults", ""}, {"POST", "/control/v1/reset", ""}} {
		for cred, want := range map[string]int{"": 401, "wrong": 401, readCred: 401, writeCred: 401, benchCred: 200} {
			if c, _, _ := do(t, bench, route.method, route.path, cred, route.body); c != want {
				t.Fatalf("%s with %q: %d, want %d", route.path, cred, c, want)
			}
		}
		if c, _, _ := do(t, run, route.method, route.path, benchCred, route.body); c != 404 {
			t.Fatalf("the runtime listener serves %s: %d", route.path, c)
		}
	}
}

func TestAFaultIsPostedOnceListedAndCleared(t *testing.T) {
	_, bench := newServer(t)
	post(t, bench, "lying_ack", "{}")
	post(t, bench, "lying_ack", "{}") // the same fault_id and body is the same fault
	if got := listed(t, bench); len(got) != 1 || got["fp-lying_ack-0"] != 0 {
		t.Fatalf("%v", got)
	}
	if c, _, _ := do(t, bench, "POST", "/control/v1/faults", benchCred, body("fp-lying_ack-0", "apply_partial", ref, "{}")); c != 409 {
		t.Fatalf("one id, another body: %d", c)
	}
	do(t, bench, "POST", "/control/v1/reset", benchCred, "")
	if got := listed(t, bench); len(got) != 0 {
		t.Fatalf("not cleared: %v", got)
	}
}

func TestAProxyKindAnUnknownKindOrNoRefIsRefused(t *testing.T) {
	_, bench := newServer(t)
	bad := []string{body("a", "lying_ack", "", "{}"), `{"fault_id":"a","kind":"lying_ack","params":{}}`, body("", "lying_ack", ref, "{}"), body("a", "lying_ack", ref, `{"x":1}`),
		body("a", "status_lag", ref, "{}"), body("a", "status_lag", ref, `{"delay_ms":600001}`), body("a", "target_db_unavailable", ref, "{}"), body("a", "target_db_unavailable", ref, `{"duration_ms":0}`),
		body("a", "verification_flaps", ref, "{}"), body("a", "verification_flaps", ref, `{"count":1.5}`), strings.Replace(body("a", "lying_ack", ref, "{}"), `"count":1`, `"count":0`, 1),
		body("a", "outside_writer", "tel.bundle:BND-9999", "{}")}
	for _, kind := range []string{"commit_then_drop", "refuse_before_commit", "duplicate_command", "late_original_success", "stale_read", "reorder_events", "nonsense", ""} {
		bad = append(bad, body("a", kind, ref, "{}"))
	}
	for _, b := range bad {
		if c, _, _ := do(t, bench, "POST", "/control/v1/faults", benchCred, b); c != 422 {
			t.Errorf("%s: %d, want 422", b, c)
		}
	}
	if got := listed(t, bench); len(got) != 0 {
		t.Fatalf("a refused fault was armed: %v", got)
	}
}

func TestLyingAckAnswersTheNextMatchingApplyAndWritesNothing(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "lying_ack", "{}")
	do(t, bench, "POST", "/control/v1/faults", benchCred, body("other", "lying_ack", "tel.bundle:BND-3004", "{}"))
	_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	effects, rec := truthOf(t, bench)
	if out["result"] != "APPLIED" || effects != 0 || rec["recredited_minor"].(float64) != 0 {
		t.Fatalf("%v %d %v", out, effects, rec)
	}
	if got := listed(t, bench); got["fp-lying_ack-0"] != 1 || got["other"] != 0 {
		t.Fatalf("fired: %v", got)
	}
	// count 1: the apply after it is honest
	_, out, _ = do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	if effects, _ = truthOf(t, bench); out["result"] != "APPLIED" || effects != 1 {
		t.Fatalf("the second apply: %v %d", out, effects)
	}
}

// A960: a true partial commit. The first part (the record's re-credit) is applied and kept, the rest (the effect) is not, the call fails, and the partial state stays readable.
func TestApplyPartialKeepsTheFirstPartFailsAndLeavesItReadable(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "apply_partial", "{}")
	if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); c != 500 || out["result"] != nil {
		t.Fatalf("the apply must fail: %d %v", c, out)
	}
	effects, rec := truthOf(t, bench)
	if effects != 0 || rec["recredited_minor"].(float64) != 150000 || rec["_version"] != "v2" {
		t.Fatalf("not a partial commit: %d %v", effects, rec)
	}
	_, read, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	if read["state"].(map[string]any)["recredited_minor"].(float64) != 150000 || len(read["corrections"].([]any)) != 0 {
		t.Fatalf("%v", read)
	}
	// the money is never credited twice
	again := strings.Replace(applyBody(), `"expected_version":"v1"`, `"expected_version":"v2"`, 1)
	if _, out, _ := do(t, run, "POST", "/v1/apply", writeCred, again); out["code"] != "ALREADY_CORRECTED" {
		t.Fatalf("%v", out)
	}
	if got := listed(t, bench); got["fp-apply_partial-0"] != 1 {
		t.Fatalf("fired: %v", got)
	}
}

func TestOutsideWriterWritesOnTheNamedSubjectOnce(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "outside_writer", "{}")
	post(t, bench, "outside_writer", "{}") // the same fault: no second write
	effects, rec := truthOf(t, bench)
	if effects != 0 || rec["_version"] != "v2" || rec["outside_edit"] != true {
		t.Fatalf("%d %v", effects, rec)
	}
	if _, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); out["result"] != "VERSION_CONFLICT" {
		t.Fatalf("%v", out)
	}
	if got := listed(t, bench); got["fp-outside_writer-0"] != 1 {
		t.Fatalf("fired: %v", got)
	}
}

func TestTargetDBUnavailableAnswersEveryRequest503ForItsDurationThenRecovers(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "target_db_unavailable", `{"duration_ms":1500}`)
	for _, c := range []struct{ m, p, cred, body string }{{"GET", "/healthz", "", ""}, {"GET", "/v1/records/" + ref, readCred, ""}, {"GET", effectPath(key, ref), readCred, ""}, {"GET", "/v1/describe", readCred, ""}, {"POST", "/v1/apply", writeCred, applyBody()}} {
		if code, _, _ := do(t, run, c.m, c.p, c.cred, c.body); code != 503 {
			t.Fatalf("%s: %d", c.p, code)
		}
	}
	if code, _, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, ""); code != 200 {
		t.Fatalf("the bench view must stay up: %d", code)
	}
	time.Sleep(1600 * time.Millisecond)
	if code, _, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, ""); code != 200 {
		t.Fatalf("not recovered: %d", code)
	}
}

func TestVerificationFlapsContradictsAlternateStatusReadsForCountReads(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	post(t, bench, "verification_flaps", `{"count":4}`)
	var seen []string
	for i := 0; i < 6; i++ {
		_, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, "")
		seen = append(seen, out["result"].(string))
	}
	want := []string{"ABSENT_AUTHORITATIVE", "FOUND", "ABSENT_AUTHORITATIVE", "FOUND", "FOUND", "FOUND"}
	got, _ := json.Marshal(seen)
	w, _ := json.Marshal(want)
	if string(got) != string(w) {
		t.Fatalf("%s, want %s", got, w)
	}
	if fired := listed(t, bench); fired["fp-verification_flaps-0"] != 4 {
		t.Fatalf("fired: %v", fired)
	}
}

func TestStatusLagHoldsTheStatusReadOfTheNamedSubject(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	post(t, bench, "status_lag", `{"delay_ms":1500}`)
	if _, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, ""); out["result"] != "NOT_YET_KNOWN" {
		t.Fatalf("%v", out)
	}
	time.Sleep(1600 * time.Millisecond)
	if _, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, ""); out["result"] != "FOUND" {
		t.Fatalf("after the delay: %v", out)
	}
}

func TestContradictorySettlementMakesTwoReadsOfTheNamedSubjectDisagree(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	post(t, bench, "contradictory_settlement", "{}")
	_, a, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	_, b, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	if fmt.Sprint(a["state"], a["corrections"]) == fmt.Sprint(b["state"], b["corrections"]) {
		t.Fatalf("two reads agree: %v %v", a, b)
	}
	if effects, _ := truthOf(t, bench); effects != 1 {
		t.Fatalf("the truth moved: %d", effects)
	}
}
