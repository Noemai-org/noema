package server

// SYNTHETIC. A1031 (REQ-ENV-009, REQ-ENV-011; INV-37): what the qualification kit needs to measure this target's in-flight horizon and finality on its clock.

import (
	"net/http/httptest"
	"strconv"
	"testing"
)

func advance(t *testing.T, truth *httptest.Server, seconds int64) {
	t.Helper()
	if c, body, _ := do(t, truth, "POST", "/control/v1/clock", benchCred, `{"advance_seconds":`+strconv.FormatInt(seconds, 10)+`}`); c != 200 {
		t.Fatalf("advance: %d %v", c, body)
	}
}

func declaredHorizon(t *testing.T, ts *httptest.Server) int64 {
	t.Helper()
	c, body, _ := do(t, ts, "GET", "/v1/describe", readCred, "")
	h, ok := body["in_flight_horizon_seconds"].(float64)
	if c != 200 || !ok {
		t.Fatalf("describe: %d %v", c, body)
	}
	return int64(h)
}

// heldPast holds the probe apply, advances the clock by seconds while it is in flight, checks what find_effect says while it is still held, releases it and gives its answer.
func heldPast(t *testing.T, ts, truth *httptest.Server, seconds int64, whileHeld string) string {
	t.Helper()
	hold(t, truth, "8000")
	done := applyAsync(t, ts)
	untilInFlight(t, ts)
	advance(t, truth, seconds)
	if r := found(t, ts); r != whileHeld {
		t.Fatalf("while it is held, %d s on: %s, want %s", seconds, r, whileHeld)
	}
	if c, body, _ := do(t, truth, "POST", "/control/v1/release", benchCred, `{"ref":"`+probeRef+`"}`); c != 200 {
		t.Fatalf("release: %d %v", c, body)
	}
	return waitFor(t, done)
}

func TestADispatchOlderThanTheHorizonOnTheClockNeverLands(t *testing.T) {
	ts, truth := newServer(t)
	if r := heldPast(t, ts, truth, declaredHorizon(t, ts)+1, "ABSENT_AUTHORITATIVE"); r != "REFUSED" {
		t.Fatalf("a dispatch past the horizon answered %s", r)
	}
	if v, r := versionOf(t, ts), found(t, ts); v != "v1" || r != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("it landed after the horizon: %s %s", v, r)
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("a new dispatch of the same key: %d %v", c, body)
	}
}

func TestADispatchInsideTheHorizonStillLands(t *testing.T) {
	ts, truth := newServer(t)
	if r := heldPast(t, ts, truth, declaredHorizon(t, ts), "NOT_YET_KNOWN"); r != "APPLIED" {
		t.Fatalf("a dispatch at the horizon answered %s", r)
	}
}

// A1117: the hold is never released by hand. The dispatch is absent as soon as the clock passes its horizon, and when the hold runs out by itself nothing is written.
func TestAnExpiredHeldDispatchNobodyReleasesIsDroppedAndNeverApplied(t *testing.T) {
	ts, truth := newServer(t)
	hold(t, truth, "1500")
	done := applyAsync(t, ts)
	untilInFlight(t, ts)
	advance(t, truth, declaredHorizon(t, ts)+1)
	if r := found(t, ts); r != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("an expired dispatch that is still held: %s", r)
	}
	if r := waitFor(t, done); r != "REFUSED" {
		t.Fatalf("when its hold ran out it answered %s", r)
	}
	if v, r := versionOf(t, ts), found(t, ts); v != "v1" || r != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("it was applied: %s %s", v, r)
	}
}

// Finality: this passes before and after A1031. It pins what the finality probe will ask.
func TestAnAppliedEffectStaysAfterAYearOnTheClock(t *testing.T) {
	ts, truth := newServer(t)
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "APPLIED" {
		t.Fatalf("apply: %d %v", c, body)
	}
	advance(t, truth, 31536000)
	if v, r := versionOf(t, ts), found(t, ts); v != "v2" || r != "FOUND" {
		t.Fatalf("after a year: %s %s", v, r)
	}
	if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != "DUPLICATE" {
		t.Fatalf("the key after a year: %d %v", c, body)
	}
}
