package chain_test

// OBS-06 · REQ-OBS-002 (the Record append is timed), REQ-AUD-001 (an append behaves the same whatever its observer does), INV-21 (time only through the clock), AGENT-16 (no value of ours).
//
// EL's P2 on noema#1630: Observe runs inside Append, while the chain head is locked and the caller's transaction is open, so an observer that blocks lengthens the head lock for every writer of
// the tenant. The observer now comes with a bound that the setting owner gives (no default in code), and Append waits for it no longer than that. SYNTHETIC clock throughout.

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var synthStart = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

// settle lets the goroutines of a test run until `done` says they have, or fails: a yield, never a wait on the real clock for a result.
func settle(t *testing.T, what string, done func() bool) {
	t.Helper()
	for i := 0; i < 2000; i++ {
		if done() {
			return
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond) // lets the scheduler run the other goroutine; no result depends on how long
	}
	t.Fatalf("%s did not happen", what)
}

func TestAnObserverNeedsAClockAnObserverAndABoundThatIsPositive(t *testing.T) {
	clk := clock.NewManual(synthStart)
	fn := func(time.Duration) {}
	for name, build := range map[string]func() (*chain.Observer, error){
		"zero bound":     func() (*chain.Observer, error) { return chain.NewObserver(clk, 0, fn) },
		"negative bound": func() (*chain.Observer, error) { return chain.NewObserver(clk, -time.Millisecond, fn) },
		"no clock":       func() (*chain.Observer, error) { return chain.NewObserver(nil, time.Second, fn) },
		"no function":    func() (*chain.Observer, error) { return chain.NewObserver(clk, time.Second, nil) },
	} {
		if o, err := build(); err == nil || o != nil {
			t.Errorf("%s: an observer was built (%v, %v)", name, o, err)
		}
	}
	if o, err := chain.NewObserver(clk, time.Nanosecond, fn); err != nil || o == nil {
		t.Fatalf("a positive bound was refused: %v", err)
	}
}

func TestAnObserverThatBlocksCannotHoldTheCallerPastTheBound(t *testing.T) {
	clk := clock.NewManual(synthStart)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	o, err := chain.NewObserver(clk, 50*time.Millisecond, func(time.Duration) { started <- struct{}{}; <-release })
	if err != nil {
		t.Fatal(err)
	}
	defer close(release)
	returned := make(chan struct{})
	go func() { o.Report(7 * time.Millisecond); close(returned) }()
	<-started
	select {
	case <-returned:
		t.Fatal("Report returned while the observer was still running and the bound had not passed")
	default:
	}
	clk.Advance(49 * time.Millisecond)
	settle(t, "the clock waiter", func() bool { return true })
	select {
	case <-returned:
		t.Fatal("Report returned one millisecond before the bound")
	default:
	}
	clk.Advance(time.Millisecond)
	settle(t, "Report returning at the bound", func() bool {
		select {
		case <-returned:
			return true
		default:
			return false
		}
	})
}

func TestWhileOneObserverCallIsStuckTheNextTimingsAreDroppedAndNoGoroutineIsStarted(t *testing.T) {
	clk := clock.NewManual(synthStart)
	release := make(chan struct{})
	var calls atomic.Int64
	o, err := chain.NewObserver(clk, time.Second, func(time.Duration) { calls.Add(1); <-release })
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan struct{})
	go func() { o.Report(time.Millisecond); close(first) }()
	settle(t, "the first call", func() bool { return calls.Load() == 1 })
	clk.Advance(time.Second)
	<-first
	before := runtime.NumGoroutine()
	for i := 0; i < 500; i++ {
		o.Report(time.Millisecond) // returns at once: the earlier call has not returned
	}
	if got := runtime.NumGoroutine() - before; got > 2 {
		t.Fatalf("%d goroutines were started while one call was stuck; want none", got)
	}
	if calls.Load() != 1 || o.Dropped() != 500 {
		t.Fatalf("calls %d dropped %d; want 1 and 500", calls.Load(), o.Dropped())
	}
	close(release)
	settle(t, "the stuck call returning", func() bool { o.Report(time.Millisecond); return calls.Load() >= 2 })
}

func TestAnObserverThatPanicsIsDroppedAndTheNextTimingIsStillTaken(t *testing.T) {
	clk := clock.NewManual(synthStart)
	var mu sync.Mutex
	var seen []time.Duration
	panicNext := true
	o, err := chain.NewObserver(clk, time.Second, func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, d)
		if panicNext {
			panicNext = false
			panic("SYNTHETIC: a broken observer")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	o.Report(time.Millisecond)
	settle(t, "the first timing", func() bool { mu.Lock(); defer mu.Unlock(); return len(seen) == 1 })
	settle(t, "the second timing", func() bool { o.Report(2 * time.Millisecond); mu.Lock(); defer mu.Unlock(); return len(seen) >= 2 })
}

// REQ-AUD-001: a slow observer does not hold an Append, and does not undo it: the event is stored and the caller gets the same Stored it would have got.
func TestASlowObserverCannotHoldAnAppendPastTheBoundAndTheEventIsStored(t *testing.T) {
	w := newWorld(t, "ten_aa")
	clk := clock.NewManual(synthStart)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	o, err := chain.NewObserver(clk, 100*time.Millisecond, func(time.Duration) { started <- struct{}{}; <-release })
	if err != nil {
		t.Fatal(err)
	}
	defer close(release)
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: w.app.Signers, Observe: o}
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	type result struct {
		got chain.Stored
		err error
	}
	done := make(chan result, 1)
	go func() { s, err := app.Append(ctx(t), tx, event("ten_aa", 1)); done <- result{s, err} }()
	<-started
	select {
	case r := <-done:
		t.Fatalf("Append returned before the bound with the observer still blocked: %+v", r)
	default:
	}
	clk.Advance(100 * time.Millisecond)
	var r result
	settle(t, "Append returning at the bound", func() bool {
		select {
		case r = <-done:
			return true
		default:
			return false
		}
	})
	if r.err != nil || r.got.EventID == "" || r.got.Seq != 1 {
		t.Fatalf("a slow observer changed the append: %+v", r)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE event_id = $1`, r.got.EventID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the event is not stored once: %d, %v", n, err)
	}
}

// Attack: sixty-four writers report at once while the hook is stuck. Exactly one reaches the hook; the other sixty-three return at once and are counted, and none starts a goroutine.
func TestManyWritersReportingAtOnceReachTheHookOnce(t *testing.T) {
	clk := clock.NewManual(synthStart)
	release := make(chan struct{})
	var calls atomic.Int64
	o, err := chain.NewObserver(clk, time.Hour, func(time.Duration) { calls.Add(1); <-release })
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-gate; o.Report(time.Millisecond) }()
	}
	close(gate)
	settle(t, "the one call that reached the hook", func() bool { return calls.Load() == 1 && o.Dropped() == 63 })
	close(release) // the hook returns, the one waiting Report with it
	wg.Wait()
	if calls.Load() != 1 || o.Dropped() != 63 {
		t.Fatalf("calls %d dropped %d; want 1 and 63", calls.Load(), o.Dropped())
	}
}
