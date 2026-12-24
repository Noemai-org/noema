package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// SYNTHETIC. A994: the qualification kit's controls, bench listener and bench credential only, and not fault kinds.

func control(t *testing.T, bench *httptest.Server, path, body string) map[string]any {
	t.Helper()
	c, out, _ := do(t, bench, "POST", path, benchCred, body)
	if c != 200 {
		t.Fatalf("%s %s: %d %v", path, body, c, out)
	}
	return out
}

// applying sends the apply in the background and delivers its answer's result.
func applying(t *testing.T, run *httptest.Server) <-chan any {
	done := make(chan any, 1)
	go func() {
		_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody())
		done <- out["result"]
	}()
	return done
}

// held waits until the status read says the apply of the key is in flight.
func held(t *testing.T, run *httptest.Server) {
	t.Helper()
	for start := time.Now(); time.Since(start) < 3*time.Second; time.Sleep(20 * time.Millisecond) {
		if _, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, ""); out["result"] == "NOT_YET_KNOWN" {
			return
		}
	}
	t.Fatal("the apply was never seen in flight")
}

func TestTheKitControlsTakeTheBenchCredentialOnly(t *testing.T) {
	run, bench := newServer(t)
	for path, b := range map[string]string{"/control/v1/subjects": `{}`, "/control/v1/hold": `{"ref":"` + ref + `","duration_ms":10}`, "/control/v1/release": `{}`, "/control/v1/fail-midway": `{"ref":"` + ref + `"}`} {
		for cred, want := range map[string]int{"": 401, readCred: 401, writeCred: 401, benchCred: 200} {
			if c, _, _ := do(t, bench, "POST", path, cred, b); c != want {
				t.Fatalf("%s with %q: %d, want %d", path, cred, c, want)
			}
		}
		if c, _, _ := do(t, run, "POST", path, benchCred, b); c != 404 {
			t.Fatalf("the runtime listener serves %s: %d", path, c)
		}
	}
}

func TestSubjectsMakesAFreshEligibleSubjectEveryTime(t *testing.T) {
	run, bench := newServer(t)
	first, second := control(t, bench, "/control/v1/subjects", `{}`)["ref"].(string), control(t, bench, "/control/v1/subjects", `{}`)["ref"].(string)
	if first == second || !strings.HasPrefix(first, "tel.bundle:") {
		t.Fatalf("%s %s", first, second)
	}
	_, read, _ := do(t, run, "GET", "/v1/records/"+first, readCred, "")
	if read["version_token"] != "v1" || read["state"].(map[string]any)["provisioning_status"] != "FAILED" || len(read["corrections"].([]any)) != 0 {
		t.Fatalf("%v", read)
	}
	b := strings.ReplaceAll(strings.Replace(applyBody(), `"BND-3001"`, fmt.Sprintf("%q", strings.TrimPrefix(first, "tel.bundle:")), 1), ref, first)
	if _, out, _ := do(t, run, "POST", "/v1/apply", writeCred, b); out["result"] != "APPLIED" {
		t.Fatalf("%v", out)
	}
}

func TestAHoldKeepsTheNextApplyInFlightUntilReleased(t *testing.T) {
	run, bench := newServer(t)
	control(t, bench, "/control/v1/hold", `{"ref":"`+ref+`","duration_ms":4000}`)
	done := applying(t, run)
	held(t, run)
	select {
	case r := <-done:
		t.Fatalf("the held apply answered: %v", r)
	case <-time.After(300 * time.Millisecond):
	}
	if effects, rec := truthOf(t, bench); effects != 0 || rec["_version"] != "v1" {
		t.Fatalf("a held apply wrote: %d %v", effects, rec)
	}
	released := time.Now()
	if out := control(t, bench, "/control/v1/release", `{}`); out["released"].(float64) != 1 {
		t.Fatalf("%v", out)
	}
	if r := <-done; r != "APPLIED" || time.Since(released) > 2*time.Second {
		t.Fatalf("%v after %v", r, time.Since(released))
	}
}

func TestAHoldEndsAfterItsDurationAndHoldsOneApplyOfItsRefOnly(t *testing.T) {
	run, bench := newServer(t)
	control(t, bench, "/control/v1/hold", `{"ref":"tel.bundle:BND-3004","duration_ms":4000}`)
	start := time.Now()
	if r := <-applying(t, run); r != "APPLIED" || time.Since(start) > 2*time.Second {
		t.Fatalf("another ref was held: %v %v", r, time.Since(start))
	}
	control(t, bench, "/control/v1/reset", ``)
	control(t, bench, "/control/v1/hold", `{"ref":"`+ref+`","duration_ms":700}`)
	start = time.Now()
	if r := <-applying(t, run); r != "DUPLICATE" || time.Since(start) < 700*time.Millisecond {
		t.Fatalf("not held for its duration: %v %v", r, time.Since(start))
	}
	start = time.Now()
	if <-applying(t, run); time.Since(start) > 600*time.Millisecond {
		t.Fatalf("held twice: %v", time.Since(start))
	}
}

func TestResetReleasesAHeldApply(t *testing.T) {
	run, bench := newServer(t)
	control(t, bench, "/control/v1/hold", `{"ref":"`+ref+`","duration_ms":4000}`)
	done := applying(t, run)
	held(t, run)
	start := time.Now()
	control(t, bench, "/control/v1/reset", ``)
	if r := <-done; r != "APPLIED" || time.Since(start) > 2*time.Second {
		t.Fatalf("%v %v", r, time.Since(start))
	}
}

func TestFailMidwayRollsBackEverythingOnce(t *testing.T) {
	run, bench := newServer(t)
	control(t, bench, "/control/v1/fail-midway", `{"ref":"`+ref+`"}`)
	if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); c != 500 || out["result"] != nil {
		t.Fatalf("%d %v", c, out)
	}
	effects, rec := truthOf(t, bench)
	if effects != 0 || rec["_version"] != "v1" || rec["recredited_minor"].(float64) != 0 {
		t.Fatalf("something persisted: %d %v", effects, rec)
	}
	if _, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, ""); out["result"] != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("%v", out)
	}
	if _, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); out["result"] != "APPLIED" {
		t.Fatalf("it fired twice: %v", out)
	}
}

func TestABadKitControlIsRefusedAndIsNotAFault(t *testing.T) {
	_, bench := newServer(t)
	for path, b := range map[string]string{"/control/v1/hold": `{"ref":"` + ref + `","duration_ms":4001}`, "/control/v1/fail-midway": `{}`, "/control/v1/subjects": `{"x":1}`, "/control/v1/release": `{"x":1}`} {
		if c, _, _ := do(t, bench, "POST", path, benchCred, b); c != 422 && c != 400 {
			t.Fatalf("%s %s: %d", path, b, c)
		}
	}
	for _, b := range []string{`{"ref":"","duration_ms":10}`, `{"ref":"` + ref + `","duration_ms":0}`} {
		if c, _, _ := do(t, bench, "POST", "/control/v1/hold", benchCred, b); c != 422 {
			t.Fatalf("%s: %d", b, c)
		}
	}
	control(t, bench, "/control/v1/fail-midway", `{"ref":"`+ref+`"}`)
	if got := listed(t, bench); len(got) != 0 {
		t.Fatalf("a kit control is listed as a fault: %v", got)
	}
}
