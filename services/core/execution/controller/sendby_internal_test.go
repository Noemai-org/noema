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
		got := c.send(context.Background(), DispatchRequest{}, synthNow.Add(-past), synthNow, time.Minute)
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
		c.send(context.Background(), DispatchRequest{}, synthNow.Add(tc.left), synthNow, tc.step)
		if spy.calls != 1 {
			t.Fatalf("%s: calls %d, want 1", tc.name, spy.calls)
		}
		if spy.limit > tc.want || spy.limit < tc.want-time.Second {
			t.Fatalf("%s: the call's time limit was %v, want about %v", tc.name, spy.limit, tc.want)
		}
	}
}
