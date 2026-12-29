package main

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func mustGate(t *testing.T, drain time.Duration) *activityGate {
	t.Helper()
	g, err := newActivityGate(drain, clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// REQ-EXE-006, INV-16, AGENT-16 (EL's finding on noema#1739): the gate of the worker's activities is refused without what its stop needs. A gate with no clock would panic when it is shut, on
// the path that must let a write finish.
func TestAGateThatCouldNotBeShutIsNotMade(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		drain time.Duration
		clk   clock.Clock
	}{"no clock": {time.Second, nil}, "no drain bound": {0, clock.System{}}, "a negative drain bound": {-time.Second, clock.System{}}} {
		if g, err := newActivityGate(c.drain, c.clk); err == nil || g != nil {
			t.Errorf("%s: gate %v, error %v; want a refusal and no gate", name, g, err)
		}
	}
	if err := mustGate(t, time.Second).shut(); err != nil {
		t.Errorf("an idle gate: %v; want it shut", err)
	}
}

// REQ-EXE-006, INV-16: a process that gives its worker no clock leaves the gate the one it was made with, so the stop still ends.
func TestPluggingNoClockKeepsTheGatesOwn(t *testing.T) {
	t.Parallel()
	g := mustGate(t, time.Second)
	(&RunningWorker{gate: g}).plug(nil, nil)
	if g.clk == nil {
		t.Fatal("the gate lost its clock: its stop would panic")
	}
	if err := g.shut(); err != nil {
		t.Errorf("shut: %v", err)
	}
}
