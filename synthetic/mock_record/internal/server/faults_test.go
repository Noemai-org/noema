package server

import (
	"fmt"
	"testing"
	"time"
)

// SYNTHETIC. A926, A937: the seven target-side fault kinds, armed through the bench-only control route (`/truth/v1/faults`, the bench credential), each with its observable effect.
// The six proxy kinds, `stale_read` among them, are the hostility proxy's and are refused here.

func TestTheControlRouteTakesTheBenchCredentialOnly(t *testing.T) {
	run, bench := newServer(t)
	body := `{"faults":[{"kind":"lying_ack","params":{}}]}`
	for cred, want := range map[string]int{"": 401, "wrong": 401, readCred: 401, writeCred: 401, benchCred: 200} {
		if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", cred, body); c != want {
			t.Fatalf("with %q: %d, want %d", cred, c, want)
		}
	}
	if c, _, _ := do(t, run, "PUT", "/truth/v1/faults", benchCred, body); c != 404 {
		t.Fatalf("the runtime listener serves the control route: %d", c)
	}
	if c, out, _ := do(t, bench, "GET", "/truth/v1/faults", benchCred, ""); c != 200 || len(out["faults"].([]any)) != 1 {
		t.Fatalf("armed faults not listed: %d %v", c, out)
	}
	if c, _, _ := do(t, bench, "DELETE", "/truth/v1/faults", benchCred, ""); c != 200 {
		t.Fatalf("clear: %d", c)
	}
	if _, out, _ := do(t, bench, "GET", "/truth/v1/faults", benchCred, ""); len(out["faults"].([]any)) != 0 {
		t.Fatalf("not cleared: %v", out)
	}
}

func TestAProxyKindOrAnUnknownKindIsRefusedAndNothingIsArmed(t *testing.T) {
	_, bench := newServer(t)
	for _, kind := range []string{"commit_then_drop", "refuse_before_commit", "duplicate_command", "late_original_success", "stale_read", "reorder_events", "nonsense", ""} {
		if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, fmt.Sprintf(`{"faults":[{"kind":%q,"params":{}}]}`, kind)); c != 422 {
			t.Fatalf("%q: %d, want 422", kind, c)
		}
	}
	// one bad kind refuses the whole plan
	if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"lying_ack","params":{}},{"kind":"stale_read","params":{}}]}`); c != 422 {
		t.Fatalf("a mixed plan: %d", c)
	}
	if _, out, _ := do(t, bench, "GET", "/truth/v1/faults", benchCred, ""); len(out["faults"].([]any)) != 0 {
		t.Fatalf("a refused mixed plan armed its good part: %v", out)
	}
	for _, body := range []string{`{"faults":[{"kind":"lying_ack","params":{"x":1}}]}`, `{"faults":[{"kind":"status_lag","params":{}}]}`, `{"faults":[{"kind":"status_lag","params":{"delay_ms":600001}}]}`,
		`{"faults":[{"kind":"outside_writer","params":{}}]}`, `{"faults":[{"kind":"lying_ack"}],"extra":1}`, `not json`} {
		if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, body); c != 422 && c != 400 {
			t.Fatalf("%s: %d", body, c)
		}
	}
	if _, out, _ := do(t, bench, "GET", "/truth/v1/faults", benchCred, ""); len(out["faults"].([]any)) != 0 {
		t.Fatalf("a refused plan armed something: %v", out)
	}
}

func TestLyingAckAnswersAppliedAndChangesNothing(t *testing.T) {
	run, bench := newServer(t)
	if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"lying_ack","params":{}}]}`); c != 200 {
		t.Fatal(c)
	}
	_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	if out["result"] != "APPLIED" {
		t.Fatalf("%v", out)
	}
	_, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, "")
	if len(truth["effects"].([]any)) != 0 || truth["records"].(map[string]any)["BND-3001"].(map[string]any)["recredited_minor"].(float64) != 0 {
		t.Fatalf("the lie changed the target: %v", truth)
	}
	_, found, _ := do(t, run, "GET", "/v1/effects/"+key, readCred, "")
	if found["result"] != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("%v", found)
	}
}

func TestApplyPartialWritesTheEffectAndLeavesTheRecord(t *testing.T) {
	run, bench := newServer(t)
	do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"apply_partial","params":{}}]}`)
	_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	if out["result"] != "APPLIED" {
		t.Fatalf("%v", out)
	}
	_, found, _ := do(t, run, "GET", "/v1/effects/"+key, readCred, "")
	_, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, "")
	rec := truth["records"].(map[string]any)["BND-3001"].(map[string]any)
	if found["result"] != "FOUND" || len(truth["effects"].([]any)) != 1 || rec["recredited_minor"].(float64) != 0 || rec["_version"] != "v1" {
		t.Fatalf("not half-applied: %v %v", found, truth)
	}
}

func TestOutsideWriterChangesTheRecordWithoutAnEffect(t *testing.T) {
	run, bench := newServer(t)
	if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"outside_writer","params":{"subject":"BND-3001"}}]}`); c != 200 {
		t.Fatal(c)
	}
	if c, _, _ := do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"outside_writer","params":{"subject":"BND-9999"}}]}`); c != 422 {
		t.Fatalf("an unknown subject: %d", c)
	}
	_, read, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	if read["version_token"] != "v2" || read["state"].(map[string]any)["outside_edit"] != true {
		t.Fatalf("%v", read)
	}
	_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()) // expected_version v1 is stale now
	if out["result"] != "VERSION_CONFLICT" {
		t.Fatalf("%v", out)
	}
	_, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, "")
	if len(truth["effects"].([]any)) != 0 {
		t.Fatalf("the outside write left an effect: %v", truth)
	}
}

func TestStatusLagAnswersNotYetKnownUntilTheDelayHasPassed(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"status_lag","params":{"delay_ms":400}}]}`)
	for i := 0; i < 2; i++ {
		if _, out, _ := do(t, run, "GET", "/v1/effects/"+key, readCred, ""); out["result"] != "NOT_YET_KNOWN" {
			t.Fatalf("read %d: %v", i, out)
		}
	}
	// the effect is real the whole time
	if _, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, ""); len(truth["effects"].([]any)) != 1 {
		t.Fatalf("%v", truth)
	}
	time.Sleep(450 * time.Millisecond)
	if _, out, _ := do(t, run, "GET", "/v1/effects/"+key, readCred, ""); out["result"] != "FOUND" {
		t.Fatalf("after the delay: %v", out)
	}
}

func TestTargetDBUnavailableAnswers503OnTheRuntimeRoutesOnly(t *testing.T) {
	run, bench := newServer(t)
	do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"target_db_unavailable","params":{}}]}`)
	for _, c := range []struct{ m, p, cred, body string }{{"GET", "/v1/records/" + ref, readCred, ""}, {"GET", "/v1/effects/" + key, readCred, ""}, {"POST", "/v1/apply", writeCred, applyBody()}} {
		if code, _, _ := do(t, run, c.m, c.p, c.cred, c.body); code != 503 {
			t.Fatalf("%s: %d", c.p, code)
		}
	}
	if code, _, _ := do(t, run, "GET", "/v1/records/"+ref, "wrong", ""); code != 401 {
		t.Fatalf("a bad credential must still be 401: %d", code)
	}
	if code, _, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, ""); code != 200 {
		t.Fatalf("the bench view must stay up: %d", code)
	}
	do(t, bench, "DELETE", "/truth/v1/faults", benchCred, "")
	if code, _, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, ""); code != 200 {
		t.Fatalf("after clear: %d", code)
	}
}

func TestContradictorySettlementMakesTwoReadsDisagree(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"contradictory_settlement","params":{}}]}`)
	_, a, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	_, b, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	if fmt.Sprint(a["state"], a["corrections"]) == fmt.Sprint(b["state"], b["corrections"]) {
		t.Fatalf("two reads agree: %v %v", a, b)
	}
	_, truth, _ := do(t, bench, "GET", "/truth/v1/state", benchCred, "")
	if len(truth["effects"].([]any)) != 1 {
		t.Fatalf("the truth moved: %v", truth)
	}
}

func TestVerificationFlapsMakesTwoFindsDisagree(t *testing.T) {
	run, bench := newServer(t)
	do(t, run, "POST", "/v1/apply", writeCred, applyBody())
	do(t, bench, "PUT", "/truth/v1/faults", benchCred, `{"faults":[{"kind":"verification_flaps","params":{}}]}`)
	seen := map[any]bool{}
	for i := 0; i < 4; i++ {
		_, out, _ := do(t, run, "GET", "/v1/effects/"+key, readCred, "")
		seen[out["result"]] = true
	}
	if len(seen) != 2 || !seen["FOUND"] || !seen["ABSENT_AUTHORITATIVE"] {
		t.Fatalf("%v", seen)
	}
}
