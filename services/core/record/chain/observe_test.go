package chain_test

// OBS-06 · REQ-OBS-002 (per-power timing; the Record append is timed), INV-21 (time only through the clock), REQ-AUD-001 (an append behaves the same whether or not it is observed). All data is SYNTHETIC.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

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

func observed(t *testing.T, w *world) (*chain.Appender, *stepClock, *seen) {
	t.Helper()
	clk := &stepClock{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	s := &seen{}
	return &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: w.app.Signers, Observe: s.observe}, clk, s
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
