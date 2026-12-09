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

func TestADisputeHoldStopsTheConnectorAndTheOutsideWriter(t *testing.T) {
	ts, truth := newServer(t)
	placed := strings.NewReplacer(probeCommand, "fin.cap.place_dispute_hold", `"amount_minor":125000,`, "", probeSlot, "fin.hold:ENT-1001").Replace(applyBody())
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, placed); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("place the hold: %d %v", c, body)
	}
	reversal := strings.NewReplacer(`"expected_version":"v1"`, `"expected_version":"v2"`, key, key[:len(key)-1]+"9").Replace(applyBody())
	for _, fault := range []string{"", "apply_partial", "crash_midway"} {
		if fault != "" {
			arm(t, truth, fault, map[string]any{})
		}
		if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, reversal); c != 200 || body["result"] != "REFUSED" || body["code"] != "SUBJECT_HELD" {
			t.Fatalf("a reversal on a held record (%q): %d %v", fault, c, body)
		}
	}
	arm(t, truth, "outside_writer", map[string]any{})
	if v, n := versionOf(t, ts), fired(t, truth, "fp-outside_writer-0"); v != "v2" || n != 0 {
		t.Fatalf("the outside writer wrote a held record: %s, fired %v", v, n)
	}
}
