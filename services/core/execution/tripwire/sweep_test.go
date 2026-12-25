package tripwire_test

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-07; A1002; SYNTHETIC): a sweep that fails part of the way. What was engaged is not engaged again, what was recorded is not recorded again, and what is
// still owed is done on a later sweep, also when the window has passed.

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

// partial is a brake and a Record that fail for the names it is told to.
type partial struct {
	mu                sync.Mutex
	failEngage        map[string]bool // by scope key
	failRecord        map[string]bool // by rule id
	held              map[string]bool
	engaged, recorded []string
	already           map[string]bool
}

func newPartial() *partial {
	return &partial{failEngage: map[string]bool{}, failRecord: map[string]bool{}, held: map[string]bool{}, already: map[string]bool{}}
}

func (p *partial) Engage(_ context.Context, _ string, s brake.Scope) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failEngage[s.Key] {
		return false, errors.New("synthetic engage failure")
	}
	was := p.held[s.Key]
	p.held[s.Key] = true
	p.engaged = append(p.engaged, s.Key)
	return was, nil
}

func (p *partial) Incident(_ context.Context, f tripwire.Firing, already bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failRecord[f.RuleID] {
		return errors.New("synthetic append failure")
	}
	p.recorded = append(p.recorded, f.RuleID)
	p.already[f.RuleID] = already
	return nil
}

func scoped(id, key string) tripwire.Rule {
	r := rule(id, 1, 1, window)
	r.Scope = obsScope(key)
	return r
}

func TestAPartialSweepNeverRecordsARuleTwice(t *testing.T) { // REQ-OPS-002: each firing is one Record event
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"), scoped("x.b", "syn.cap.beta"), scoped("x.c", "syn.cap.gamma"))
	for _, c := range []string{"syn.cap.alpha", "syn.cap.beta", "syn.cap.gamma"} {
		staleOn(o, clk, c, "usr_synth0001")
	}
	p := newPartial()
	p.failEngage["syn.cap.beta"] = true
	if err := o.Sweep(context.Background(), p, p); err == nil {
		t.Fatal("the failed rule was not reported")
	}
	if !slices.Equal(p.recorded, []string{"x.a", "x.c"}) {
		t.Fatalf("recorded %v; want the two rules that engaged", p.recorded)
	}
	p.failEngage["syn.cap.beta"] = false
	for i := 0; i < 3; i++ {
		if err := o.Sweep(context.Background(), p, p); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(p.recorded, []string{"x.a", "x.c", "x.b"}) || !slices.Equal(p.engaged, []string{"syn.cap.alpha", "syn.cap.gamma", "syn.cap.beta"}) {
		t.Fatalf("engaged %v, recorded %v; want each rule once", p.engaged, p.recorded)
	}
}

func TestAnIncidentThatCouldNotBeRecordedIsRecordedLaterWithoutEngagingAgain(t *testing.T) { // an operator's clear between the two is not undone by the retry
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	stale(o, clk, "usr_synth0001")
	p := newPartial()
	p.failRecord["x.a"] = true
	if err := o.Sweep(context.Background(), p, p); err == nil {
		t.Fatal("the failed record was not reported")
	}
	p.held["syn.cap.alpha"] = false // an operator clears
	p.failRecord["x.a"] = false
	for i := 0; i < 2; i++ {
		if err := o.Sweep(context.Background(), p, p); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.engaged) != 1 || p.held["syn.cap.alpha"] || !slices.Equal(p.recorded, []string{"x.a"}) || p.already["x.a"] {
		t.Fatalf("engaged %v (held %v), recorded %v (already %v); want one engage, one record of a scope that was clear, and the clear kept", p.engaged, p.held["syn.cap.alpha"], p.recorded, p.already["x.a"])
	}
}

func TestAFiringThatCouldNotEngageIsStillOwedAfterItsWindow(t *testing.T) { // INV-03: a database that was away for longer than the window does not lose the brake
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	stale(o, clk, "usr_synth0001")
	p := newPartial()
	p.failEngage["syn.cap.alpha"] = true
	if err := o.Sweep(context.Background(), p, p); err == nil {
		t.Fatal("the failed engage was not reported")
	}
	stale(o, clk, "usr_synth0002") // the rule is met again while it is still owed: one act, not two
	if err := o.Sweep(context.Background(), p, p); err == nil {
		t.Fatal("the failed engage was not reported again")
	}
	clk.Advance(2 * time.Duration(window) * time.Millisecond)
	p.failEngage["syn.cap.alpha"] = false
	for i := 0; i < 2; i++ {
		if err := o.Sweep(context.Background(), p, p); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.engaged) != 1 || len(p.recorded) != 1 {
		t.Fatalf("engaged %v, recorded %v; want the owed firing once", p.engaged, p.recorded)
	}
}

func TestANewFiringWhileARecordIsOwedEngagesAgain(t *testing.T) { // the owed record is not a reason to leave a new firing without its brake
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	stale(o, clk, "usr_synth0001")
	p := newPartial()
	p.failRecord["x.a"] = true
	if err := o.Sweep(context.Background(), p, p); err == nil {
		t.Fatal("the failed record was not reported")
	}
	stale(o, clk, "usr_synth0002")
	p.failRecord["x.a"] = false
	if err := o.Sweep(context.Background(), p, p); err != nil {
		t.Fatal(err)
	}
	if len(p.engaged) != 2 || len(p.recorded) != 2 || !p.already["x.a"] {
		t.Fatalf("engaged %v, recorded %v (the last already engaged: %v); want both firings done, the second on an engaged scope", p.engaged, p.recorded, p.already["x.a"])
	}
}

func TestSweepsAtTheSameTimeActOnce(t *testing.T) { // run with -race
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	stale(o, clk, "usr_synth0001")
	p := newPartial()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := o.Sweep(context.Background(), p, p); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(p.engaged) != 1 || len(p.recorded) != 1 {
		t.Fatalf("16 sweeps engaged %v and recorded %v; want one of each", p.engaged, p.recorded)
	}
}
