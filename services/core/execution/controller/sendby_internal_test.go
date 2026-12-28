package controller

// ING-17, A2080, design v4.3 §11.2, INV-03, AGENT-08: E9's send is bounded by the commitment's deadline on the clock interface. SYNTHETIC times (AGENT-25).

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// deadlineSpy records whether it was called and the time limit its context carried.
type deadlineSpy struct {
	calls int
	limit time.Duration
}

func (d *deadlineSpy) Dispatch(ctx context.Context, _ DispatchRequest) TransportResult {
	d.calls++
	if dl, ok := ctx.Deadline(); ok {
		d.limit = dl.Sub(clock.System{}.Now())
	}
	return TransportResult{Class: TransportAck2xx, ExternalAck: "SYNTHETIC"}
}

var synthNow = time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC) // SYNTHETIC

func TestASendPastItsDeadlineIsNeverMadeAndIsUnknown(t *testing.T) {
	for _, past := range []time.Duration{0, time.Nanosecond, time.Hour} {
		spy := &deadlineSpy{}
		m := &Metrics{}
		c := &Controller{Out: spy, Metrics: m}
		got, unjudged := c.send(context.Background(), DispatchRequest{}, synthNow.Add(-past), synthNow, time.Minute)
		if !unjudged {
			t.Fatalf("deadline %v before now: a send that was never made must be given back to the circuit unjudged, not counted as the target's failure", past)
		}
		if spy.calls != 0 {
			t.Fatalf("deadline %v before now: the target was called %d time(s), want 0", past, spy.calls)
		}
		if Classify(got) != StateOutcomeUnknown {
			t.Fatalf("deadline %v before now: %+v classifies as %s, want %s (nothing is assumed)", past, got, Classify(got), StateOutcomeUnknown)
		}
		if m.LateSendsRefused() != 1 {
			t.Fatalf("deadline %v before now: %s = %d, want 1", past, MetricLateSendsRefused, m.LateSendsRefused())
		}
	}
}

func TestTheCallsOwnTimeLimitIsTheShorterOfTheStepAndTheTimeLeft(t *testing.T) {
	cases := []struct {
		name       string
		left, step time.Duration
		want       time.Duration
	}{
		{"the time left is shorter", 2 * time.Second, time.Minute, 2 * time.Second},
		{"the step is shorter", time.Hour, 3 * time.Second, 3 * time.Second},
	}
	for _, tc := range cases {
		spy := &deadlineSpy{}
		c := &Controller{Out: spy}
		_, _ = c.send(context.Background(), DispatchRequest{}, synthNow.Add(tc.left), synthNow, tc.step)
		if spy.calls != 1 {
			t.Fatalf("%s: calls %d, want 1", tc.name, spy.calls)
		}
		if spy.limit > tc.want || spy.limit < tc.want-time.Second {
			t.Fatalf("%s: the call's time limit was %v, want about %v", tc.name, spy.limit, tc.want)
		}
	}
}

// waitSpy answers only when its context ends, as a target that says nothing does.
type waitSpy struct{}

func (waitSpy) Dispatch(ctx context.Context, _ DispatchRequest) TransportResult {
	<-ctx.Done()
	return TransportResult{Class: TransportTimeout}
}

func TestTheCallerLeavingIsToldApartFromTheStepsOwnTimeout(t *testing.T) {
	c := &Controller{Out: waitSpy{}}
	gone, leave := context.WithCancel(context.Background())
	leave()
	if _, left := c.send(gone, DispatchRequest{}, synthNow.Add(time.Hour), synthNow, time.Hour); !left {
		t.Fatal("the caller's context ended and send did not say the caller left")
	}
	if _, left := c.send(context.Background(), DispatchRequest{}, synthNow.Add(time.Hour), synthNow, time.Millisecond); left {
		t.Fatal("the step's own timeout ended the call and send said the caller left: the target's silence would not count against its circuit")
	}
}
