package chain

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Observer is the hook that receives the time the database part of an Append took (OBS-06; REQ-OBS-002), with the bound that the setting owner gives it. Append runs the hook while the chain head is
// locked and the caller's transaction is open, so a hook that blocks would lengthen the head lock for every writer of the tenant (EL on noema#1630). The hook therefore runs in its own goroutine and
// Append waits for it no longer than the bound, read from the clock the Observer was given (INV-21).
//
//   - There is no default bound and no zero bound: NewObserver refuses one (AGENT-16). The value is the Founder's.
//   - One call at a time. While an earlier call has not returned, a new timing is dropped (counted by Dropped) and no goroutine is started, so a hook that never returns costs one goroutine, not one for
//     every Append.
//   - A panic of the hook is caught and dropped. A timing is diagnostic and decides nothing (AGENT-21): the event is already written, or refused, and an Append behaves the same whatever the hook does.
//
// An Observer is shared by every Appender that is given it, and is safe for concurrent use.
type Observer struct {
	fn      func(elapsed time.Duration)
	clk     clock.Clock
	bound   time.Duration
	busy    atomic.Bool
	dropped atomic.Int64
}

// NewObserver makes the hook bounded. It refuses a missing clock, a missing function and a bound that is not positive.
func NewObserver(clk clock.Clock, bound time.Duration, fn func(elapsed time.Duration)) (*Observer, error) {
	switch {
	case clk == nil:
		return nil, errors.New(errPrefix + "an observer needs the clock it measures its bound on")
	case fn == nil:
		return nil, errors.New(errPrefix + "an observer needs a function")
	case bound <= 0:
		return nil, errors.New(errPrefix + "an observer needs a bound greater than zero (it has no default)")
	}
	return &Observer{fn: fn, clk: clk, bound: bound}, nil
}

// Report hands one timing to the hook and returns when the hook has returned or the bound has passed, whichever is first. A nil Observer does nothing.
func (o *Observer) Report(elapsed time.Duration) {
	if o == nil {
		return
	}
	if !o.busy.CompareAndSwap(false, true) {
		o.dropped.Add(1)
		return
	}
	done := make(chan struct{})
	go func() {
		defer func() {
			_ = recover() // a broken diagnostic must not undo an append (AGENT-21)
			o.busy.Store(false)
			close(done)
		}()
		o.fn(elapsed)
	}()
	select {
	case <-done:
	case <-o.clk.After(o.bound):
	}
}

// Dropped is the number of timings that were not handed to the hook because an earlier call had not returned.
func (o *Observer) Dropped() int64 { return o.dropped.Load() }
