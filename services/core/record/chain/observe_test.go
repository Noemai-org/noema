package chain_test

// OBS-06 · REQ-OBS-002 (per-power timing; the Record append is timed), INV-21 (time only through the clock), REQ-AUD-001 (an append behaves the same whether or not it is observed). All data is SYNTHETIC.

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// stepClock moves 3 ms at every read, and counts the reads. It is SYNTHETIC.
type stepClock struct {
	mu    sync.Mutex
	now   time.Time
	reads int
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	c.now = c.now.Add(3 * time.Millisecond)
	return c.now
}
func (c *stepClock) After(time.Duration) <-chan time.Time { panic("not used") }

type seen struct {
	mu sync.Mutex
	d  []time.Duration
}

func (s *seen) observe(d time.Duration) { s.mu.Lock(); s.d = append(s.d, d); s.mu.Unlock() }

// boundedObserver wraps fn in the Observer that Appender.Observe now takes. The bound is a test value on a simulated clock that never advances here, so the hook is always waited for (OBS-06, A2381: the
// production bound has no default and is the Founder's; observer_bound_test.go proves the bound itself).
func boundedObserver(t testing.TB, fn func(time.Duration)) *chain.Observer {
	t.Helper()
	o, err := chain.NewObserver(clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)), time.Hour, fn)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func observed(t *testing.T, w *world) (*chain.Appender, *stepClock, *seen) {
	t.Helper()
	clk := &stepClock{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	s := &seen{}
	return &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: w.app.Signers, Observe: boundedObserver(t, s.observe)}, clk, s
}

// REQ-OBS-002, INV-21: an append that reaches the database is observed once, with the time the clock measured.
func TestAnAppendIsObservedOnceWithTheClocksTime(t *testing.T) {
	w := newWorld(t, "ten_aa")
	app, _, s := observed(t, w)
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := app.Append(ctx(t), tx, event("ten_aa", 1)); err != nil {
		t.Fatal(err)
	}
	if len(s.d) != 1 {
		t.Fatalf("%d observations; want exactly 1", len(s.d))
	}
	if s.d[0] <= 0 || s.d[0]%(3*time.Millisecond) != 0 {
		t.Fatalf("observed %v; want a positive multiple of the clock's 3 ms step (the time comes from the clock, never from time.Now)", s.d[0])
	}
}

// REQ-OBS-002: an event refused before the database is not observed: nothing was timed.
func TestAnEventRefusedBeforeTheDatabaseIsNotObserved(t *testing.T) {
	w := newWorld(t, "ten_aa")
	app, _, s := observed(t, w)
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	bad := event("ten_aa", 1)
	bad.EventType = "NOT_AN_EVENT"
	if _, err := app.Append(ctx(t), tx, bad); err == nil {
		t.Fatal("an invalid event was appended")
	}
	unsigned := event("ten_aa", 2)
	unsigned.WrittenBy = "core-nobody"
	if _, err := app.Append(ctx(t), tx, unsigned); err == nil {
		t.Fatal("an event of an emitter with no signer was appended")
	}
	if len(s.d) != 0 {
		t.Fatalf("%d observations for events refused before the database; want 0", len(s.d))
	}
}

// REQ-OBS-002: an append that fails in the database is observed once as well: the time was spent, and the failure is the caller's.
func TestAnAppendThatFailsInTheDatabaseIsObservedOnce(t *testing.T) {
	w := newWorld(t, "ten_aa")
	app, _, s := observed(t, w)
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `SELECT * FROM a_table_that_does_not_exist`); err == nil {
		t.Fatal("the poisoning statement succeeded")
	}
	var _ pgx.Tx = tx
	if _, err := app.Append(ctx(t), tx, event("ten_aa", 1)); err == nil {
		t.Fatal("an append in an aborted transaction succeeded")
	}
	if len(s.d) != 1 {
		t.Fatalf("%d observations; want exactly 1", len(s.d))
	}
}

// REQ-AUD-001, REQ-OBS-002 (the review of noema#1630): a timing is diagnostic, so an observer that panics changes no append: the event is stored once, the caller gets the same answer and the
// transaction still commits.
func TestAnObserverThatPanicsChangesNoAppend(t *testing.T) {
	w := newWorld(t, "ten_aa")
	app, _, _ := observed(t, w)
	calls := 0
	app.Observe = boundedObserver(t, func(time.Duration) { calls++; panic("SYNTHETIC: a broken observer") })
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var got chain.Stored
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Errorf("the observer's panic reached the caller of Append: %v", p)
			}
		}()
		got, err = app.Append(ctx(t), tx, event("ten_aa", 1))
	}()
	if err != nil || calls != 1 || got.EventID == "" {
		t.Fatalf("stored %+v, %v, observer called %d times; want the event, no error and one call", got, err, calls)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if n, err := chain.Verify(ctx(t), w.admin, "ten_aa"); err != nil || n == 0 {
		t.Fatalf("%d events verified, %v", n, err)
	}
}

// REQ-AUD-001: with no observer an append reads the clock exactly as before (once, for the event time) and the stored event is the same.
func TestAnAppenderWithNoObserverReadsTheClockAsBefore(t *testing.T) {
	w := newWorld(t, "ten_aa")
	clk := &stepClock{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: w.app.Signers}
	tx, err := w.pool("ten_aa").Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	before := clk.reads
	if _, err := app.Append(ctx(t), tx, event("ten_aa", 1)); err != nil {
		t.Fatal(err)
	}
	// ids.New reads the clock once for the event ID's time part, and Append once for the event time: two reads, with or without an observer's none.
	if got := clk.reads - before; got != 2 {
		t.Fatalf("an unobserved append read the clock %d times; want 2 (the ID and the event time)", got)
	}
}

// REQ-OBS-002, SoT 48 (the budgets are not worsened): the cost of the observer on a real append. 60 appends each, without and with the observer, on the real clock; the numbers are printed (nanoseconds,
// SYNTHETIC sandbox, local PostgreSQL) and nothing is compared to a threshold: the SoT 48 numbers stay targets.
func TestTheObserverAddsNothingMeasurableToARealAppend(t *testing.T) {
	w := newWorld(t, "ten_aa")
	sysClk := clock.System{}
	run := func(observe func(time.Duration)) []time.Duration {
		var hook *chain.Observer
		if observe != nil {
			hook = boundedObserver(t, observe)
		}
		app := &chain.Appender{Clock: sysClk, IDs: w.app.IDs, Signers: w.app.Signers, Observe: hook}
		var out []time.Duration
		for i := 0; i < 60; i++ {
			tx, err := w.pool("ten_aa").Begin(ctx(t))
			if err != nil {
				t.Fatal(err)
			}
			t0 := sysClk.Now()
			if _, err := app.Append(ctx(t), tx, event("ten_aa", i)); err != nil {
				t.Fatal(err)
			}
			out = append(out, sysClk.Now().Sub(t0))
			if err := tx.Commit(ctx(t)); err != nil {
				t.Fatal(err)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	q := func(d []time.Duration, percent int) int64 { return int64(d[(len(d)-1)*percent/100]) }
	before := run(nil)
	after := run(func(time.Duration) {})
	t.Logf("Record append, ns, without the observer: P50 %d P95 %d P99 %d", q(before, 50), q(before, 95), q(before, 99))
	t.Logf("Record append, ns, with the observer:    P50 %d P95 %d P99 %d", q(after, 50), q(after, 95), q(after, 99))
}
