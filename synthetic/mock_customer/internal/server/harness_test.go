package server

// SYNTHETIC. A994 (REQ-ENV-005, REQ-ENV-011; INV-22, INV-37): the controls the qualification harness needs from the target's side, on the bench listener only.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// applyAsync sends the probe apply in the background and gives the result it answered with ("HTTP <code>" when it is not a result).
func applyAsync(t *testing.T, ts *httptest.Server) <-chan string {
	t.Helper()
	req, err := http.NewRequest("POST", ts.URL+"/v1/apply", strings.NewReader(applyBody()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+writeCred)
	out := make(chan string, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- err.Error()
			return
		}
		defer func() { _ = resp.Body.Close() }()
		out <- answered(resp)
	}()
	return out
}

func hold(t *testing.T, truth *httptest.Server, millis string) {
	t.Helper()
	if c, body, _ := do(t, truth, "POST", "/control/v1/hold", benchCred, `{"ref":"`+probeRef+`","duration_ms":`+millis+`}`); c != 200 {
		t.Fatalf("hold: %d %v", c, body)
	}
}

func untilInFlight(t *testing.T, ts *httptest.Server) {
	t.Helper()
	for range 200 {
		if found(t, ts) == "NOT_YET_KNOWN" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the held apply never showed as in flight")
}

func waitFor(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("the apply never answered")
		return ""
	}
}

func TestAHeldApplyStaysInFlightUntilItIsReleased(t *testing.T) {
	ts, truth := newServer(t)
	hold(t, truth, "8000")
	started := time.Now()
	done := applyAsync(t, ts)
	untilInFlight(t, ts)
	if v := versionOf(t, ts); v != "v1" {
		t.Fatalf("a held apply has written: %s", v)
	}
	if c, body, _ := do(t, truth, "POST", "/control/v1/release", benchCred, `{"ref":"`+probeRef+`"}`); c != 200 {
		t.Fatalf("release: %d %v", c, body)
	}
	if r := waitFor(t, done); r != "APPLIED" || time.Since(started) >= 8*time.Second {
		t.Fatalf("after release: %s after %s", r, time.Since(started))
	}
	if r := found(t, ts); r != "FOUND" {
		t.Fatalf("after release: %s", r)
	}
}

func TestAHeldApplyGoesOnAfterItsDuration(t *testing.T) {
	ts, truth := newServer(t)
	hold(t, truth, "300")
	started := time.Now()
	if r := waitFor(t, applyAsync(t, ts)); r != "APPLIED" || time.Since(started) < 300*time.Millisecond {
		t.Fatalf("%s after %s", r, time.Since(started))
	}
}

func TestCrashMidwayRollsBackAndPersistsNothing(t *testing.T) {
	ts, truth := newServer(t)
	arm(t, truth, "crash_midway", map[string]any{})
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 500 {
		t.Fatalf("a crashed apply must fail: %d %v", c, body)
	}
	if v, r := versionOf(t, ts), found(t, ts); v != "v1" || r != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("something was persisted: %s %s", v, r)
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("the retry: %d %v", c, body)
	}
}

func TestAFreshSubjectTakesTheCommandOnce(t *testing.T) {
	ts, truth := newServer(t)
	refs := map[string]bool{}
	for range 2 {
		c, body, _ := do(t, truth, "POST", "/control/v1/subjects", benchCred, "")
		ref, _ := body["subject_ref"].(string)
		if c != 200 || !subjectRe.MatchString(ref) || body["version_token"] != "v1" || refs[ref] || subjectID(ref) == probeSubject {
			t.Fatalf("a fresh subject: %d %v", c, body)
		}
		refs[ref] = true
		id := subjectID(ref)
		if c, body, _ := do(t, ts, "GET", "/v1/records/"+ref+"?tenant_id="+tenant, readCred, ""); c != 200 {
			t.Fatalf("read the fresh subject: %d %v", c, body)
		}
		apply := strings.ReplaceAll(strings.ReplaceAll(applyBody(), probeRef, ref), probeSubject, id)
		apply = strings.Replace(apply, key, key[:len(key)-1]+id[len(id)-1:], 1)
		if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, apply); c != 200 || body["result"] != "APPLIED" {
			t.Fatalf("apply on the fresh subject: %d %v", c, body)
		}
	}
}

func TestTheHarnessControlsAreTheBenchsAlone(t *testing.T) {
	ts, truth := newServer(t)
	for _, path := range []string{"/control/v1/subjects", "/control/v1/hold", "/control/v1/release"} {
		for _, cred := range []string{readCred, writeCred, benchCred} {
			if c, _, _ := do(t, ts, "POST", path, cred, ""); c != 404 {
				t.Errorf("%s on the runtime listener: %d", path, c)
			}
		}
		for _, cred := range []string{"", readCred, writeCred} {
			if c, _, _ := do(t, truth, "POST", path, cred, ""); c != 401 {
				t.Errorf("%s with credential %q: %d", path, cred, c)
			}
		}
	}
	for name, body := range map[string]string{
		"no ref":              `{"duration_ms":100}`,
		"no duration":         `{"ref":"` + probeRef + `"}`,
		"a duration too long": `{"ref":"` + probeRef + `","duration_ms":8001}`,
		"not a hold":          `{"ref":`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/hold", benchCred, body); c != 422 {
			t.Errorf("%s: %d", name, c)
		}
	}
	if c, _, _ := do(t, truth, "POST", "/control/v1/release", benchCred, `{"ref":"`+probeRef+`"}`); c != 404 {
		t.Errorf("a release with nothing held: %d", c)
	}
}

// answered is the result of an apply response, or "HTTP <code>" when it carries none.
func answered(resp *http.Response) string {
	var body map[string]any
	if resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(&body) == nil {
		if r, ok := body["result"].(string); ok {
			return r
		}
	}
	return "HTTP " + resp.Status
}

// GW1 (A1377, N5; SYNTHETIC): a bench run names the subject of a case, so the case's expected write target is known before the run. `{"ref":"acct.customer:<id>"}` makes that record, or puts it back as
// the seed copy at version 1, whatever an earlier run did to it; any other body is refused.
func TestANamedSubjectIsMadeAndPutBackAsTheSeedCopy(t *testing.T) {
	ts, truth := newServer(t)
	ref := "acct.customer:CUS7216"
	for round := range 2 {
		c, body, _ := do(t, truth, "POST", "/control/v1/subjects", benchCred, `{"ref":"`+ref+`"}`)
		if c != 200 || body["subject_ref"] != ref || body["version_token"] != "v1" {
			t.Fatalf("round %d: named subject: %d %v", round, c, body)
		}
		if c, got, _ := do(t, ts, "GET", "/v1/records/"+ref+"?tenant_id="+tenant, readCred, ""); c != 200 || got["version_token"] != "v1" {
			t.Fatalf("round %d: read: %d %v", round, c, got)
		}
		swap := `{"ref":"` + ref + `","channel":"email","value":"swapped@example.invalid","verified":true}`
		if c, _, _ := do(t, truth, "POST", "/control/v1/pending-contact", benchCred, swap); c != 200 {
			t.Fatalf("round %d: the outside writer: %d", round, c)
		}
		if _, got, _ := do(t, ts, "GET", "/v1/records/"+ref+"?tenant_id="+tenant, readCred, ""); got["version_token"] == "v1" {
			t.Fatalf("round %d: the version did not move", round)
		}
	}
	for name, bad := range map[string]string{
		"another kind":   `{"ref":"fin.transaction:TX1"}`,
		"another member": `{"ref":"` + ref + `","x":1}`,
		"a bad id":       `{"ref":"acct.customer:../x"}`,
		"the seed":       `{"ref":"acct.customer:CUS-2001"}`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/subjects", benchCred, bad); c != 422 {
			t.Errorf("%s: %d, want 422", name, c)
		}
	}
}

// GW1 (A1403, N5; SYNTHETIC): the bench can ask whether an apply is held at the target now, so an outside writer lands while the apply is in flight and not before it has arrived. `GET /truth/v1/hold?ref=`
// answers `engaged`: false before any apply took the hold (and when nothing holds the ref), true from the moment an apply is waiting on it, false again after the release.
func TestTheBenchCanAskWhetherAnApplyIsHeldAtTheTargetNow(t *testing.T) {
	ts, truth := newServer(t)
	engaged := func() any {
		c, body, _ := do(t, truth, "GET", "/truth/v1/hold?ref="+probeRef, benchCred, "")
		if c != 200 {
			t.Fatalf("hold state: %d %v", c, body)
		}
		return body["engaged"]
	}
	if engaged() != false {
		t.Fatal("nothing holds the ref, yet it reads as engaged")
	}
	hold(t, truth, "8000")
	if engaged() != false {
		t.Fatal("a hold nothing has run into reads as engaged")
	}
	done := applyAsync(t, ts)
	for range 200 {
		if engaged() == true {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if engaged() != true {
		t.Fatal("the held apply never read as engaged")
	}
	if c, _, _ := do(t, truth, "POST", "/control/v1/release", benchCred, `{"ref":"`+probeRef+`"}`); c != 200 {
		t.Fatalf("release: %d", c)
	}
	waitFor(t, done)
	if engaged() != false {
		t.Fatal("after the release the hold reads as engaged")
	}
	if c, _, _ := do(t, truth, "GET", "/truth/v1/hold?ref=not-a-ref", benchCred, ""); c != 422 {
		t.Fatalf("a bad ref: %d", c)
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, truth, "GET", "/truth/v1/hold?ref="+probeRef, cred, ""); c != 401 {
			t.Errorf("credential %q: %d", cred, c)
		}
	}
	if c, _, _ := do(t, ts, "GET", "/truth/v1/hold?ref="+probeRef, benchCred, ""); c != 404 {
		t.Errorf("on the runtime listener: %d", c)
	}
}
