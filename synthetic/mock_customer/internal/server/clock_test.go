package server

// SYNTHETIC. A1017 (REQ-ENV-009, REQ-ENV-011; INV-22: the control is the benchmark's alone). The benchmark advances this target's clock, and a dispute hold stops every writer.

import (
	"strings"
	"testing"
	"time"
)

func asOf(t *testing.T, body map[string]any) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, body["as_of"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestTheBenchAdvancesTheTargetsClockAndAKeyIsStillHonoured(t *testing.T) {
	ts, truth := newServer(t)
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("apply: %d %v", c, body)
	}
	_, before, _ := do(t, ts, "GET", recordPath(), readCred, "")
	c, body, _ := do(t, truth, "POST", "/control/v1/clock", benchCred, `{"advance_seconds":3601}`)
	if c != 200 || body["now"] == nil {
		t.Fatalf("advance: %d %v", c, body)
	}
	_, after, _ := do(t, ts, "GET", recordPath(), readCred, "")
	if got := asOf(t, after).Sub(asOf(t, before)); got != 3601*time.Second || after["as_of"] != body["now"] {
		t.Fatalf("the clock moved %s, to %v and not %v", got, after["as_of"], body["now"])
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "DUPLICATE" {
		t.Fatalf("the key after the advance: %d %v", c, body)
	}
	if c, same, _ := do(t, truth, "POST", "/control/v1/clock", benchCred, `{"advance_seconds":0}`); c != 200 || same["now"] != body["now"] {
		t.Fatalf("an advance of nothing: %d %v", c, same)
	}
}

func TestTheClockRouteIsTheBenchsAloneAndOnlyGoesForward(t *testing.T) {
	ts, truth := newServer(t)
	good := `{"advance_seconds":1}`
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "POST", "/control/v1/clock", cred, good); c != 404 {
			t.Errorf("the runtime listener has no clock route: %d", c)
		}
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/clock", cred, good); c != 401 {
			t.Errorf("credential %q: %d", cred, c)
		}
	}
	for name, body := range map[string]string{
		"backwards":      `{"advance_seconds":-1}`,
		"nothing said":   `{}`,
		"too far":        `{"advance_seconds":31536001}`,
		"a part":         `{"advance_seconds":1.5}`,
		"another member": `{"advance_seconds":1,"to":"2027-01-01T00:00:00Z"}`,
		"not a message":  `{"advance_seconds":`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/clock", benchCred, body); c != 422 {
			t.Errorf("%s: %d", name, c)
		}
	}
}

func TestAFrozenRecordStopsTheConnectorAndTheOutsideWriter(t *testing.T) {
	ts, truth := newServer(t)
	if c, _, _ := do(t, ts, "POST", "/control/v1/freeze", benchCred, `{"ref":"`+probeRef+`"}`); c != 404 {
		t.Fatalf("the runtime listener has no freeze route: %d", c)
	}
	if c, body, _ := do(t, truth, "POST", "/control/v1/freeze", benchCred, `{"ref":"`+probeRef+`"}`); c != 200 || body["result"] != "FROZEN" {
		t.Fatalf("freeze: %d %v", c, body)
	}
	before := versionOf(t, ts)
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, strings.ReplaceAll(applyBody(), `"expected_version":"v1"`, `"expected_version":"`+before+`"`)); c != 200 || body["result"] != "REFUSED" || body["code"] != "SUBJECT_HELD" {
		t.Fatalf("a write on a frozen record: %d %v", c, body)
	}
	arm(t, truth, "outside_writer", map[string]any{})
	if v, n := versionOf(t, ts), fired(t, truth, "fp-outside_writer-0"); v != before || n != 0 {
		t.Fatalf("the outside writer wrote a frozen record: %s, fired %v", v, n)
	}
}

// A1363 (SYNTHETIC): the outside writer's control of the pending contact is on the bench listener only, answers without the value, and moves the version.
func TestThePendingContactIsReplacedOnTheBenchListenerOnly(t *testing.T) {
	ts, truth := newServer(t)
	body := `{"ref":"` + probeRef + `","channel":"email","value":"swapped@example.invalid","verified":true}`
	if c, _, _ := do(t, ts, "POST", "/control/v1/pending-contact", benchCred, body); c != 404 {
		t.Fatalf("the runtime listener has no such route: %d", c)
	}
	before := versionOf(t, ts)
	c, got, _ := do(t, truth, "POST", "/control/v1/pending-contact", benchCred, body)
	if c != 200 || got["result"] != "PENDING_CONTACT_SET" || len(got) != 1 {
		t.Fatalf("set: %d %v", c, got)
	}
	if after := versionOf(t, ts); after == before {
		t.Fatal("the version did not move")
	}
	for name, bad := range map[string]string{
		"a channel that is not one": `{"ref":"` + probeRef + `","channel":"fax","value":"x","verified":true}`,
		"no value":                  `{"ref":"` + probeRef + `","channel":"email","value":"","verified":true}`,
		"another member":            `{"ref":"` + probeRef + `","channel":"email","value":"x","verified":true,"to":"y"}`,
	} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/pending-contact", benchCred, bad); c != 422 {
			t.Errorf("%s: %d", name, c)
		}
	}
}

// A1565 (BEN-AUTH-0953; SYNTHETIC): the outside writer's control carries, optionally, whether the contact changed recently; it moves the version and answers without the value; a member that is not a boolean is refused.
func TestThePendingContactControlCarriesWhetherTheContactChangedRecently(t *testing.T) {
	ts, truth := newServer(t)
	before := versionOf(t, ts)
	body := `{"ref":"` + probeRef + `","channel":"email","value":"swapped@example.invalid","verified":true,"recently_changed":true}`
	c, got, _ := do(t, truth, "POST", "/control/v1/pending-contact", benchCred, body)
	if c != 200 || got["result"] != "PENDING_CONTACT_SET" || len(got) != 1 {
		t.Fatalf("set: %d %v", c, got)
	}
	if after := versionOf(t, ts); after == before {
		t.Fatal("the version did not move")
	}
	if c, state, _ := do(t, ts, "GET", recordPath(), readCred, ""); c != 200 {
		t.Fatalf("read: %d", c)
	} else if f, _ := state["state"].(map[string]any); f["contact_recently_changed"] != "YES" {
		t.Fatalf("the read says %v", f["contact_recently_changed"])
	}
	bad := `{"ref":"` + probeRef + `","channel":"email","value":"x","verified":true,"recently_changed":"yes"}`
	if c, _, _ := do(t, truth, "POST", "/control/v1/pending-contact", benchCred, bad); c != 422 {
		t.Errorf("a recently_changed that is not a boolean: %d", c)
	}
}
