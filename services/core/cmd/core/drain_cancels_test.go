package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// drain_cancels_test.go (EXE-19; SR's condition 2 on noema#1739; REQ-EXE-006, INV-07, AGENT-08): a drain that gives up ends the calls that are still inside, before the process closes the
// pools they write to. Without it a write could still be sent, for as long as its activity's own deadline, by a process that can no longer record its answer. SYNTHETIC throughout.

// held is a lapse applier (the worker's one write port, AMB-05) that waits until its context ends or the test lets it go, and says which it was.
type held struct {
	started, letGo chan struct{}
	ended          chan error
}

func newHeld() *held {
	return &held{started: make(chan struct{}, 1), letGo: make(chan struct{}), ended: make(chan error, 1)}
}

func (h *held) ApplyLapse(ctx context.Context, _, _, _ string) (workflows.LapseApplied, error) {
	h.started <- struct{}{}
	select {
	case <-ctx.Done():
		h.ended <- ctx.Err()
		return workflows.LapseApplied{}, context.Cause(ctx)
	case <-h.letGo:
		h.ended <- ctx.Err()
		return workflows.LapseApplied{}, nil
	}
}

// inside starts one call through a gate on clk and returns once the call is in its port.
func inside(t *testing.T, clk spClock) (*activityGate, *held, chan error) {
	t.Helper()
	g, err := newActivityGate(spDrain, clk)
	if err != nil {
		t.Fatal(err)
	}
	h, got := newHeld(), make(chan error, 1)
	go func() {
		_, err := boundedLapseApplier{h, activityBound{g, time.Hour}}.ApplyLapse(context.Background(), spTenant, spInvestigation, "EXPIRE")
		got <- err
	}()
	<-h.started
	return g, h, got
}

func within(t *testing.T, what string, c <-chan error) error {
	t.Helper()
	select {
	case err := <-c:
		return err
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing ended it, and its own deadline is an hour away", what)
		return nil
	}
}

func TestADrainThatGivesUpEndsTheCallsStillInside(t *testing.T) {
	t.Parallel()
	clk := newSpClock()
	g, h, got := inside(t, clk)
	shut := make(chan error, 1)
	go func() { shut <- g.shut() }()
	clk.awaitDrain(t)
	clk.Advance(spDrain - time.Millisecond)
	if err := g.over.Err(); err != nil {
		t.Fatalf("the call was ended before the drain's limit: %v", err)
	}
	clk.Advance(time.Millisecond)
	if err := within(t, "the drain", shut); !errors.Is(err, ErrWorkerDrainTimeout) {
		t.Fatalf("shut: %v; want ErrWorkerDrainTimeout", err)
	}
	// Canceled, never DeadlineExceeded: the Controller reads it as a caller that left, and the write's outcome stays unknown (INV-07).
	if err := within(t, "the call", h.ended); !errors.Is(err, context.Canceled) {
		t.Errorf("the port saw %v; want context.Canceled", err)
	}
	if err := within(t, "the activity", got); !errors.Is(err, ErrWorkerDrainTimeout) {
		t.Errorf("the activity's error %v does not say why it was ended", err)
	}
}

func TestADrainThatFinishesEndsNoCall(t *testing.T) {
	t.Parallel()
	clk := newSpClock()
	g, h, got := inside(t, clk)
	shut := make(chan error, 1)
	go func() { shut <- g.shut() }()
	clk.awaitDrain(t)
	if err := g.over.Err(); err != nil {
		t.Fatalf("the call was ended while the drain still waited for it: %v", err)
	}
	close(h.letGo)
	if err := within(t, "the call", h.ended); err != nil {
		t.Errorf("the port's context ended with %v while the drain still waited for it", err)
	}
	if err := within(t, "the activity", got); err != nil {
		t.Errorf("the activity: %v", err)
	}
	if err := within(t, "the drain", shut); err != nil {
		t.Errorf("shut: %v", err)
	}
}

// AGENT-13: the line says how many calls were ended and nothing about them.
func TestTheDrainsLineSaysHowManyCallsItEnded(t *testing.T) {
	t.Parallel()
	p := &ptProbe{block: make(chan struct{}), started: make(chan string, 2)}
	clk := newSpClock()
	proc, conn, sink, _ := spProcess(t, t.Context(), p, clk, spDial)
	first, second := spHold(conn, p), spHold(conn, p)
	closed := make(chan struct{})
	go func() { proc.Close(); close(closed) }()
	clk.awaitDrain(t)
	clk.Advance(spDrain)
	<-closed
	close(p.block)
	<-first
	<-second
	lines := sink.drainLines()
	if len(lines) != 1 {
		t.Fatalf("drain lines %q; want one", lines)
	}
	var got struct{ Ended string }
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil || got.Ended != "2" {
		t.Errorf("line %s (%v); want ended 2", lines[0], err)
	}
}

// Only the calls that are still inside are counted: one that has left is not one that was ended.
func TestADrainCountsOnlyTheCallsStillInside(t *testing.T) {
	t.Parallel()
	g := mustGate(t, time.Millisecond)
	var leave []func()
	for range 3 {
		l, err := g.enter()
		if err != nil {
			t.Fatal(err)
		}
		leave = append(leave, l)
	}
	leave[0]()
	var over drainTimeout
	if err := g.shut(); !errors.As(err, &over) || over.ended != 2 {
		t.Errorf("shut: %v, %d ended; want 2", err, over.ended)
	}
	leave[1]()
	leave[2]()
}

// lastLeaves is a clock whose limit passes in the same moment as the last call leaves.
type lastLeaves struct {
	clock.Clock
	leave func()
}

func (c lastLeaves) After(time.Duration) <-chan time.Time {
	c.leave()
	passed := make(chan time.Time, 1)
	passed <- time.Time{}
	return passed
}

func TestACallThatLeavesAsTheLimitPassesIsNotReportedAsEnded(t *testing.T) {
	t.Parallel()
	for range 200 {
		g := mustGate(t, time.Second)
		l, err := g.enter()
		if err != nil {
			t.Fatal(err)
		}
		g.clk = lastLeaves{g.clk, l}
		if err := g.shut(); err != nil {
			t.Fatalf("shut: %v; want nil, no call was inside", err)
		}
	}
}
