package clock_test

// STM-01 (A1191; REQ-VER-004, INV-21; SYNTHETIC): the clock gains After(d). The synthetic clock fires it when it is advanced, never by waiting, so the sweep that is the fallback of the Temporal
// timer is tested with no real time. The system clock's After waits for real.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var afterStart = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) // SYNTHETIC

func fired(c <-chan time.Time) (time.Time, bool) {
	select {
	case at := <-c:
		return at, true
	default:
		return time.Time{}, false
	}
}

func TestTheSimulatedClocksAfterFiresWhenAdvancedPastItAndNotBefore(t *testing.T) {
	m := clock.NewManual(afterStart)
	c := m.After(time.Minute)
	if _, ok := fired(c); ok {
		t.Fatal("After fired before the clock moved")
	}
	m.Advance(59 * time.Second)
	if _, ok := fired(c); ok {
		t.Fatal("After fired a second early")
	}
	m.Advance(time.Second)
	at, ok := fired(c)
	if !ok {
		t.Fatal("After did not fire when the clock reached it")
	}
	if !at.Equal(afterStart.Add(time.Minute)) {
		t.Fatalf("After gave %v, want the instant it was due: %v", at, afterStart.Add(time.Minute))
	}
}

func TestTheSimulatedClocksAfterFiresOnceAndEachCallHasItsOwnChannel(t *testing.T) {
	m := clock.NewManual(afterStart)
	a, b := m.After(time.Minute), m.After(2*time.Minute)
	m.Advance(time.Minute)
	if _, ok := fired(a); !ok {
		t.Fatal("the first After did not fire")
	}
	if _, ok := fired(b); ok {
		t.Fatal("the second After fired with the first")
	}
	m.Advance(time.Hour)
	if _, ok := fired(a); ok {
		t.Fatal("an After fired twice")
	}
	if _, ok := fired(b); !ok {
		t.Fatal("the second After did not fire")
	}
}

func TestTheSimulatedClocksAfterOfNothingFiresAtOnce(t *testing.T) {
	m := clock.NewManual(afterStart)
	for _, d := range []time.Duration{0, -time.Second} {
		if _, ok := fired(m.After(d)); !ok {
			t.Fatalf("After(%v) did not fire at once", d)
		}
	}
}

func TestTheSystemClocksAfterWaitsForRealTime(t *testing.T) {
	select {
	case <-clock.System{}.After(time.Millisecond):
	case <-time.After(5 * time.Second):
		t.Fatal("the system clock's After did not fire")
	}
}

func TestTheSimulatedClockCountsTheAftersThatHaveNotFired(t *testing.T) {
	m := clock.NewManual(afterStart)
	if n := m.Pending(); n != 0 {
		t.Fatalf("Pending = %d on a new clock", n)
	}
	m.After(time.Minute)
	m.After(time.Hour)
	if n := m.Pending(); n != 2 {
		t.Fatalf("Pending = %d, want 2", n)
	}
	m.Advance(time.Minute)
	if n := m.Pending(); n != 1 {
		t.Fatalf("Pending = %d after one fired, want 1", n)
	}
}
