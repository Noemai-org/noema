package main

// OBS-06 · REQ-OBS-001 (the signature-invalid gate counts from the Record), DEBT-02 criterion 2 (forged receipt signature, SECURITY_EVENT, metric, rule), AGENT-16 (the interval has no default and
// is required), AGENT-21 (a gate whose source is down is not read as a zero), INV-21 (the schedule runs on the injected clock). The reader is a real function over rows; no mock library. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

func sigRow(seq int64) chain.Row {
	return chain.Row{Seq: seq, EventType: "SECURITY_EVENT", Body: `{"kind":"SIGNATURE_INVALID"}`}
}
func otherRow(seq int64, typ string) chain.Row {
	return chain.Row{Seq: seq, EventType: typ, Body: `{}`}
}

// fakeChains is a chain reader over rows held for each tenant; a tenant can be made to fail.
type fakeChains struct {
	mu    sync.Mutex
	rows  map[string][]chain.Row
	fail  map[string]bool
	calls map[string]int
	dl    time.Duration
}

func (f *fakeChains) read(ctx context.Context, tenant string) ([]chain.Row, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[tenant]++
	if d, ok := ctx.Deadline(); ok {
		f.dl = d.Sub(clock.System{}.Now())
	}
	if f.fail[tenant] {
		return nil, errors.New("synthetic read failure")
	}
	return append([]chain.Row(nil), f.rows[tenant]...), nil
}

func sigGate(t *testing.T, o *obsMetrics) (value uint64, shown string) {
	t.Helper()
	c, _ := o.std.Counter(gateSignatureInvalid)
	return c.Value(), obsText(t, o)
}

// AGENT-16: the interval is read from NOEMA_METRICS_OBSERVE_INTERVAL_MS, has no default, and a present invalid value is an error that names the setting and never the value.
func TestTheObserveIntervalIsRequiredHasNoDefaultAndIsCheckedWithoutEchoingIt(t *testing.T) {
	env := func(v string) Env {
		return Env{Getenv: func(k string) string { return map[string]string{EnvMetricsObserveInterval: v}[k] }}
	}
	if d, on, err := observeInterval(env("")); on || err != nil || d != 0 {
		t.Fatalf("absent: %v %v %v; want off, no error, no value", d, on, err)
	}
	if d, on, err := observeInterval(env("30000")); !on || err != nil || d != 30*time.Second {
		t.Fatalf("30000: %v %v %v", d, on, err)
	}
	for _, bad := range []string{"0", "-5", "abc", "1.5", " 7", "9999999999999999999", "030000x"} {
		_, on, err := observeInterval(env(bad))
		leaks := len(strings.TrimSpace(bad)) > 3 && err != nil && strings.Contains(err.Error(), strings.TrimSpace(bad))
		if err == nil || on || !strings.Contains(err.Error(), EnvMetricsObserveInterval) || leaks {
			t.Errorf("%q: on=%v err=%v; want an error that names the setting and not the value", bad, on, err)
		}
	}
}

// REQ-OBS-001, DEBT-02: a SIGNATURE_INVALID event on the Record is counted once however many passes read it, and only that kind of event is counted.
func TestAPassCountsASignatureInvalidEventOnceAndNothingElse(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {otherRow(1, "DECISION_MADE"), sigRow(2), otherRow(3, "SECURITY_EVENT")}}}
	obs := newRecordObserver(o, []string{"ten_aa"}, f.read, time.Minute, nil)
	if v, shown := sigGate(t, o); v != 0 || strings.Contains(shown, gateSignatureInvalid+" 0\n") {
		t.Fatalf("before the first pass: value %d, and the gate must read NO SOURCE:\n%s", v, shown)
	}
	for i := 0; i < 3; i++ {
		if n := obs.Pass(context.Background()); n != 0 {
			t.Fatalf("pass %d: %d failures", i, n)
		}
	}
	v, shown := sigGate(t, o)
	if v != 1 || !strings.Contains(shown, gateSignatureInvalid+" 1\n") {
		t.Fatalf("value %d after three passes over one event:\n%s", v, shown)
	}
	f.rows["ten_aa"] = append(f.rows["ten_aa"], sigRow(4))
	obs.Pass(context.Background())
	if v, _ := sigGate(t, o); v != 2 {
		t.Fatalf("a new event after the cursor: value %d; want 2", v)
	}
}

// REQ-OBS-001: after a good pass the gate reads a counter at zero; before any pass it read NO SOURCE.
func TestAGoodPassAttachesTheSignatureGateAtZero(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {otherRow(1, "DECISION_MADE")}}}
	obs := newRecordObserver(o, []string{"ten_aa"}, f.read, time.Minute, nil)
	if !strings.Contains(obsText(t, o), "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Fatal("before a pass the gate must say NO SOURCE")
	}
	obs.Pass(context.Background())
	if out := obsText(t, o); !strings.Contains(out, gateSignatureInvalid+" 0\n") || strings.Contains(out, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Fatalf("after a good pass:\n%s", out)
	}
}

// AGENT-21: when a read fails the source is down: the gate goes back to NO SOURCE (a zero is not health), the failure is reported without its text, the other tenants are still observed, and the next good pass attaches again.
func TestAFailedReadTakesTheGateBackToNoSourceAndTheNextGoodPassRestoresIt(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {sigRow(1)}, "ten_bb": {otherRow(1, "DECISION_MADE")}}, fail: map[string]bool{"ten_bb": true}}
	var reported []string
	obs := newRecordObserver(o, []string{"ten_aa", "ten_bb"}, f.read, time.Minute, func(tenant string, err error) { reported = append(reported, tenant+":"+err.Error()) })
	if n := obs.Pass(context.Background()); n != 1 {
		t.Fatalf("%d failures; want 1", n)
	}
	if v, _ := sigGate(t, o); v != 1 {
		t.Fatalf("the healthy tenant was not observed: %d", v)
	}
	f.fail["ten_bb"] = false
	f.rows["ten_aa"] = nil
	if n := obs.Pass(context.Background()); n != 0 {
		t.Fatalf("%d failures after recovery", n)
	}
	if !strings.Contains(obsText(t, o), gateSignatureInvalid+" 1\n") {
		t.Fatal("the count was lost")
	}
	if len(reported) != 1 {
		t.Fatalf("reported %v", reported)
	}

	// With nothing counted and the read down, the zero must not show.
	o2, _ := newObs(t)
	f2 := &fakeChains{fail: map[string]bool{"ten_aa": true}}
	newRecordObserver(o2, []string{"ten_aa"}, f2.read, time.Minute, nil).Pass(context.Background())
	if out := obsText(t, o2); strings.Contains(out, gateSignatureInvalid+" 0\n") || !strings.Contains(out, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Fatalf("a failed read left a clean zero:\n%s", out)
	}
}

// REQ-OBS-001: tenants have separate cursors (the same sequence number in two chains is two events), and a read is bound by the interval.
func TestEachTenantHasItsOwnCursorAndEachReadItsOwnDeadline(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {sigRow(1)}, "ten_bb": {sigRow(1)}}}
	obs := newRecordObserver(o, []string{"ten_aa", "ten_bb"}, f.read, 45*time.Second, nil)
	obs.Pass(context.Background())
	if v, _ := sigGate(t, o); v != 2 {
		t.Fatalf("value %d; want 2 (one for each tenant)", v)
	}
	if f.dl <= 0 || f.dl > 45*time.Second {
		t.Fatalf("a read's deadline is %v; want within the 45 s interval", f.dl)
	}
}

// INV-21: the schedule runs on the injected clock: a pass at once, then one each time the clock moves by the interval, and none when it does not; Run ends when its context ends.
func TestTheObserverRunsOnTheInjectedClockAndStopsWithItsContext(t *testing.T) {
	o, _ := newObs(t)
	clk := clock.NewManual(obsStart)
	o.clk = clk
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {otherRow(1, "DECISION_MADE")}}}
	obs := newRecordObserver(o, []string{"ten_aa"}, f.read, time.Minute, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- obs.Run(ctx) }()
	waitUntil(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.calls["ten_aa"] == 1 && clk.Pending() == 1 })
	clk.Advance(59 * time.Second)
	time.Sleep(20 * time.Millisecond)
	f.mu.Lock()
	if f.calls["ten_aa"] != 1 {
		t.Fatalf("a pass ran before the interval: %d", f.calls["ten_aa"])
	}
	f.mu.Unlock()
	clk.Advance(time.Second)
	waitUntil(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.calls["ten_aa"] == 2 })
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("Run ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop with its context")
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the condition was not reached")
}

// AGENT-21: a gate that was attached by a good pass goes back to NO SOURCE the moment a later read fails (a zero read from a source that is down is not health), with no count to show.
func TestAGateAttachedByAGoodPassGoesBackToNoSourceWhenALaterReadFails(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {otherRow(1, "DECISION_MADE")}}}
	obs := newRecordObserver(o, []string{"ten_aa"}, f.read, time.Minute, nil)
	obs.Pass(context.Background())
	if !strings.Contains(obsText(t, o), "\n"+gateSignatureInvalid+" 0\n") {
		t.Fatal("the good pass did not attach the gate")
	}
	f.fail = map[string]bool{"ten_aa": true}
	obs.Pass(context.Background())
	if out := obsText(t, o); strings.Contains(out, "\n"+gateSignatureInvalid+" 0\n") || !strings.Contains(out, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Fatalf("the source is down and the gate still reads a zero:\n%s", out)
	}
}

// txRecorder is a Record login that only notes how the transaction was asked for, and refuses it.
type txRecorder struct{ opts pgx.TxOptions }

func (r *txRecorder) BeginTx(_ context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	r.opts = o
	return nil, errors.New("synthetic: not a database")
}

type txDBs struct{ r *txRecorder }

func (d txDBs) For(string) (reconstruct.TxBeginner, error) { return d.r, nil }

// DEBT-04, REQ-AUD-003: the observer reads the Record only in a read-only REPEATABLE READ transaction, as the reconstruction does.
func TestTheObserverReadsInAReadOnlyRepeatableReadTransaction(t *testing.T) {
	rec := &txRecorder{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := recordsReader(txDBs{rec})(ctx, "ten_aa"); err == nil {
		t.Fatal("the synthetic login answered")
	}
	if rec.opts.IsoLevel != pgx.RepeatableRead || rec.opts.AccessMode != pgx.ReadOnly {
		t.Fatalf("transaction options %+v; want REPEATABLE READ and read only", rec.opts)
	}
}
