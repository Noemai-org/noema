package controller_test

// EXE-02 follow-up, A2030 (REQ-EXE-006, REQ-OPS-003, REQ-RCV-002; INV-07, INV-12, AGENT-07, AGENT-16): the sweeper `Controller.Recover` had no caller. RecoverAged skips an attempt that
// may still be in flight, and RecoveryLoop calls it every round for every tenant, on a REQUIRED interval and deadline (no default). The sweeper never dispatches: a stranded attempt
// gets one OUTCOME_UNKNOWN receipt and nothing is sent again. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// strandedWorld spends a grant and dies right after the spend commits (nothing dispatched, no receipt).
func strandedWorld(t *testing.T) *World {
	t.Helper()
	w := NewWorld(secret)
	now := w.Clock.Now()
	g := w.IssueGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute))
	w.Store(g)
	c := controllerFor(w, func(p controller.Point) error {
		if p == controller.PointAfterSpend {
			return controller.ErrCrash
		}
		return nil
	})
	ctx, cancel := deadline()
	defer cancel()
	if _, err := c.Execute(ctx, TenantID, g.Grant.GrantID); !errors.Is(err, controller.ErrCrash) {
		t.Fatalf("the crash was not reached: %v", err)
	}
	if s := w.Snapshot(); s.Pending != 1 || len(s.Dispatches) != 0 {
		t.Fatalf("setup: pending %d, dispatches %d; want 1 and 0", s.Pending, len(s.Dispatches))
	}
	return w
}

func recovererOver(w *World, spentAt time.Time) *controller.Controller {
	w.SpentAtOverride = &spentAt
	return controllerFor(w, nil)
}

// EC-E09, INV-07 (A2030): an attempt younger than the minimum age may still be in flight in a live Execute, so the sweeper leaves it; at the minimum age it writes the one
// OUTCOME_UNKNOWN receipt and dispatches nothing.
func TestRecoverAgedLeavesAYoungAttemptAndReceiptsAnOldOne(t *testing.T) {
	const minAge = 10 * time.Minute
	for _, c := range []struct {
		name    string
		age     time.Duration
		written int
	}{
		{"one nanosecond younger than the minimum", minAge - time.Nanosecond, 0},
		{"exactly the minimum age", minAge, 1},
		{"older", minAge + time.Hour, 1},
		{"spent in the future (the clock went back)", -time.Minute, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := strandedWorld(t)
			ctx, cancel := deadline()
			defer cancel()
			n, err := recovererOver(w, w.Clock.Now().Add(-c.age)).RecoverAged(ctx, TenantID, minAge)
			if err != nil || n != c.written {
				t.Fatalf("RecoverAged = (%d, %v); want (%d, nil)", n, err, c.written)
			}
			s := w.Snapshot()
			if s.Pending != 1-c.written {
				t.Errorf("%d attempts without a receipt; want %d", s.Pending, 1-c.written)
			}
			if len(s.Dispatches) != 0 {
				t.Errorf("the sweeper dispatched %d times; it must never dispatch (EC-E09)", len(s.Dispatches))
			}
			if c.written == 1 {
				rc := s.Receipts["grt_1#1"]
				if rc.State != controller.StateOutcomeUnknown || rc.TransportResult != "SWEEPER_NO_RECEIPT" {
					t.Errorf("receipt %+v; want OUTCOME_UNKNOWN from the sweeper", rc)
				}
			}
		})
	}
}

// AGENT-16, AGENT-07: the minimum age is required and positive (no default), and a context with no deadline is refused, as Recover's is.
func TestRecoverAgedRefusesAMissingMinimumAgeAndANoDeadlineContext(t *testing.T) {
	w := strandedWorld(t)
	old := w.Clock.Now().Add(-time.Hour)
	ctx, cancel := deadline()
	defer cancel()
	for _, minAge := range []time.Duration{0, -time.Second} {
		if n, err := recovererOver(w, old).RecoverAged(ctx, TenantID, minAge); err == nil || n != 0 {
			t.Errorf("minAge %v: (%d, %v); want an error and no receipt", minAge, n, err)
		}
	}
	if n, err := recovererOver(w, old).RecoverAged(context.Background(), TenantID, time.Minute); err == nil || n != 0 {
		t.Errorf("no deadline: (%d, %v); want an error and no receipt", n, err)
	}
	if s := w.Snapshot(); s.Pending != 1 {
		t.Errorf("a refused call wrote a receipt: pending %d", s.Pending)
	}
}

// ---- the loop ----

type call struct {
	tenant   string
	minAge   time.Duration
	deadline time.Duration // time left on the context when called, by the manual clock's wall: only "has one" and "at most Timeout" are asserted
	has      bool
}

type recFake struct {
	mu      *sync.Mutex
	calls   *[]call
	tenant  string
	written int
	err     error
	cancel  func()
}

func (r recFake) RecoverAged(ctx context.Context, tenant string, minAge time.Duration) (int, error) {
	d, has := ctx.Deadline()
	left := time.Duration(0)
	if has {
		left = d.Sub(clock.System{}.Now())
	}
	r.mu.Lock()
	*r.calls = append(*r.calls, call{tenant: tenant, minAge: minAge, deadline: left, has: has})
	r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	return r.written, r.err
}

type loopRig struct {
	l      *controller.RecoveryLoop
	w      *World
	mu     sync.Mutex
	calls  []call
	errs   []string
	wrote  []string
	cancel context.CancelFunc
	done   chan error
}

const (
	every   = 7 * time.Minute
	timeout = 11 * time.Second
	minAge  = 13 * time.Minute
)

func newLoopRig(tenants ...string) *loopRig {
	r := &loopRig{w: NewWorld(secret), done: make(chan error, 1)}
	rec := map[string]controller.Recoverer{}
	for _, t := range tenants {
		rec[t] = recFake{mu: &r.mu, calls: &r.calls, tenant: t}
	}
	r.l = &controller.RecoveryLoop{Clock: r.w.Clock, Every: every, Timeout: timeout, MinAge: minAge, Tenants: tenants, Recoverers: rec,
		OnError:   func(t string, err error) { r.mu.Lock(); r.errs = append(r.errs, t); r.mu.Unlock() },
		OnWritten: func(t string, n int) { r.mu.Lock(); r.wrote = append(r.wrote, t); r.mu.Unlock() }}
	return r
}

func (r *loopRig) start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() { r.done <- r.l.Run(ctx) }()
	r.armed()
}

// armed waits until the loop has set its next timer. The clock never fires a timer that is set after an advance, so a test that advances before this can lose a round.
func (r *loopRig) armed() {
	for i := 0; i < 2000 && r.w.Clock.Pending() == 0; i++ {
		time.Sleep(time.Millisecond)
	}
}

func (r *loopRig) stop(t *testing.T) {
	t.Helper()
	r.cancel()
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatalf("Run returned %v on cancel; want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func (r *loopRig) callsNow() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]call(nil), r.calls...)
}

func (r *loopRig) waitCalls(t *testing.T, n int) []call {
	t.Helper()
	for i := 0; i < 3000; i++ {
		if c := r.callsNow(); len(c) >= n {
			return c
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("expected %d calls, saw %d", n, len(r.callsNow()))
	return nil
}

// AGENT-16, REQ-OPS-003 (A2030): the interval, the deadline and the minimum age are REQUIRED and have no default; so are the clock, the tenants, a recoverer for each tenant and both
// reporters. An incomplete loop refuses at once and calls nothing.
func TestTheRecoveryLoopRefusesAnyMissingRequiredPart(t *testing.T) {
	for name, mutate := range map[string]func(r *loopRig){
		"no clock":                 func(r *loopRig) { r.l.Clock = nil },
		"no interval":              func(r *loopRig) { r.l.Every = 0 },
		"a negative interval":      func(r *loopRig) { r.l.Every = -time.Second },
		"no deadline":              func(r *loopRig) { r.l.Timeout = 0 },
		"no minimum age":           func(r *loopRig) { r.l.MinAge = 0 },
		"no tenants":               func(r *loopRig) { r.l.Tenants = nil },
		"a tenant with no sweeper": func(r *loopRig) { r.l.Tenants = append(r.l.Tenants, "ten_zz") },
		"no error reporter":        func(r *loopRig) { r.l.OnError = nil },
		"no written reporter":      func(r *loopRig) { r.l.OnWritten = nil },
		"a nil sweeper":            func(r *loopRig) { r.l.Recoverers["ten_aa"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := newLoopRig("ten_aa")
			mutate(r)
			r.w.Clock.Advance(24 * time.Hour)
			if err := r.l.Run(context.Background()); !errors.Is(err, controller.ErrRecoveryLoopConfig) {
				t.Fatalf("Run = %v; want ErrRecoveryLoopConfig", err)
			}
			if c := r.callsNow(); len(c) != 0 {
				t.Errorf("an incomplete loop called the sweeper %d times", len(c))
			}
		})
	}
}

// REQ-EXE-006, INV-12: nothing runs before the interval has passed; then each tenant is swept once, in the given order, by its own sweeper, under a deadline of at most the required
// timeout and with the required minimum age.
func TestTheRecoveryLoopSweepsEveryTenantInOrderEachRoundUnderItsOwnDeadline(t *testing.T) {
	r := newLoopRig("ten_aa", "ten_bb")
	r.start()
	defer r.stop(t)
	r.w.Clock.Advance(every - time.Nanosecond)
	time.Sleep(20 * time.Millisecond)
	if c := r.callsNow(); len(c) != 0 {
		t.Fatalf("a round ran %d calls before the interval", len(c))
	}
	r.w.Clock.Advance(time.Nanosecond)
	c := r.waitCalls(t, 2)
	if c[0].tenant != "ten_aa" || c[1].tenant != "ten_bb" {
		t.Errorf("order %q then %q; want ten_aa then ten_bb", c[0].tenant, c[1].tenant)
	}
	for _, x := range c[:2] {
		if !x.has || x.deadline <= 0 || x.deadline > timeout {
			t.Errorf("%s: deadline %v (has=%v); want one of at most %v", x.tenant, x.deadline, x.has, timeout)
		}
		if x.minAge != minAge {
			t.Errorf("%s: minimum age %v; want %v", x.tenant, x.minAge, minAge)
		}
	}
	r.armed()
	r.w.Clock.Advance(every)
	if c := r.waitCalls(t, 4); c[2].tenant != "ten_aa" || c[3].tenant != "ten_bb" {
		t.Errorf("second round order %q, %q", c[2].tenant, c[3].tenant)
	}
}

// AGENT-07, EC-E16: one tenant's failure is reported with that tenant and does not stop the others or the next round; receipts written are reported with the tenant and the count.
func TestARecoveryErrorIsReportedAndTheOtherTenantsAreStillSwept(t *testing.T) {
	r := newLoopRig("ten_aa", "ten_bb", "ten_cc")
	r.l.Recoverers["ten_aa"] = recFake{mu: &r.mu, calls: &r.calls, tenant: "ten_aa", err: errors.New("boom")}
	r.l.Recoverers["ten_cc"] = recFake{mu: &r.mu, calls: &r.calls, tenant: "ten_cc", written: 2}
	r.start()
	defer r.stop(t)
	r.w.Clock.Advance(every)
	r.waitCalls(t, 3)
	time.Sleep(20 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.errs) != 1 || r.errs[0] != "ten_aa" {
		t.Errorf("errors reported for %v; want [ten_aa]", r.errs)
	}
	if len(r.wrote) != 1 || r.wrote[0] != "ten_cc" {
		t.Errorf("written reported for %v; want [ten_cc] (and none for a tenant that wrote nothing)", r.wrote)
	}
}

// Clock jumps: a jump of many intervals runs one round, not one per missed interval, and a step backwards is ignored by the clock and runs nothing.
func TestAClockJumpRunsOneRoundAndABackwardStepRunsNone(t *testing.T) {
	r := newLoopRig("ten_aa")
	r.start()
	defer r.stop(t)
	r.w.Clock.Advance(-time.Hour)
	time.Sleep(20 * time.Millisecond)
	if c := r.callsNow(); len(c) != 0 {
		t.Fatalf("a backward step ran %d calls", len(c))
	}
	r.w.Clock.Advance(1000 * every)
	r.waitCalls(t, 1)
	time.Sleep(30 * time.Millisecond)
	if c := r.callsNow(); len(c) != 1 {
		t.Errorf("a jump of 1000 intervals ran %d calls; want 1", len(c))
	}
}

// Cancel in the middle of a round: the tenants after it are not swept, and Run returns nil.
func TestACancelDuringARoundStopsBeforeTheNextTenant(t *testing.T) {
	r := newLoopRig("ten_aa", "ten_bb")
	r.start()
	r.l.Recoverers["ten_aa"] = recFake{mu: &r.mu, calls: &r.calls, tenant: "ten_aa", cancel: r.cancel}
	r.w.Clock.Advance(every)
	r.waitCalls(t, 1)
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatalf("Run = %v; want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if c := r.callsNow(); len(c) != 1 {
		t.Errorf("%d calls; want only the first tenant's", len(c))
	}
}

// SEC-24 (EL P2 on noema#1841): a *SettleError of a pass is reported to OnSettleError, not to OnError, and the receipts the pass wrote are still reported; with no OnSettleError it goes to OnError, as before.
func TestASettleFailureOfAPassIsReportedApartFromAReceiptFailure(t *testing.T) {
	for _, withHook := range []bool{true, false} {
		r := newLoopRig("ten_aa")
		r.l.Recoverers["ten_aa"] = recFake{mu: &r.mu, calls: &r.calls, tenant: "ten_aa", written: 2, err: &controller.SettleError{Err: errors.New("the Record is unreachable")}} // SYNTHETIC
		var settle []string
		if withHook {
			r.l.OnSettleError = func(tn string, err error) { r.mu.Lock(); settle = append(settle, tn); r.mu.Unlock() }
		}
		r.start()
		r.w.Clock.Advance(every)
		r.waitCalls(t, 1)
		r.stop(t)
		r.mu.Lock()
		gotErrs, gotSettle, gotWrote := len(r.errs), len(settle), len(r.wrote)
		r.mu.Unlock()
		wantErrs, wantSettle := 1, 0
		if withHook {
			wantErrs, wantSettle = 0, 1
		}
		if gotErrs != wantErrs || gotSettle != wantSettle || gotWrote != 1 {
			t.Errorf("hook=%v: OnError %d, OnSettleError %d, OnWritten %d; want %d, %d, 1", withHook, gotErrs, gotSettle, gotWrote, wantErrs, wantSettle)
		}
	}
}
