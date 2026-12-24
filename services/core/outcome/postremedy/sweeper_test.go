package postremedy_test

// STM-01 (A1191; REQ-VER-004, REQ-VER-007; INV-21, INV-30; SYNTHETIC): the sweep loop. One goroutine, stopped by its context, waits on the injected clock's After and sweeps each tenant, once per
// interval. The Temporal timer is the primary closer of a watch; this loop is the REQ-VER-004 fallback, and it closes nothing itself: it calls the writer's SweepDue.

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var sweepStart = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) // SYNTHETIC

type sweepProbe struct {
	mu       sync.Mutex
	swept    []string
	deadline []bool
	fail     map[string]error
	errs     []string
}

func (p *sweepProbe) sweep(ctx context.Context, tenant string) (postremedy.SweepReport, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := ctx.Deadline()
	p.swept, p.deadline = append(p.swept, tenant), append(p.deadline, ok)
	return postremedy.SweepReport{}, p.fail[tenant]
}

func (p *sweepProbe) onError(tenant string, _ error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errs = append(p.errs, tenant)
}

func (p *sweepProbe) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.swept)
}

type running struct {
	cancel context.CancelFunc
	done   chan error
}

func start(t *testing.T, clk *clock.Manual, p *sweepProbe, tenants ...string) running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s := &postremedy.Sweeper{Clock: clk, Every: time.Minute, Timeout: 10 * time.Second, Tenants: tenants, Sweep: p.sweep, OnError: p.onError}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(cancel)
	waitFor(t, func() bool { return clk.Pending() == 1 }, "the loop to wait on the clock")
	return running{cancel: cancel, done: done}
}

// waitFor yields the processor until the condition holds; it never sleeps, and gives up after a bounded number of yields.
func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	for i := 0; i < 2_000_000; i++ {
		if cond() {
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("gave up waiting for %s", what)
}

func TestTheSweepLoopSweepsEveryTenantOncePerIntervalAndNotBefore(t *testing.T) {
	clk, p := clock.NewManual(sweepStart), &sweepProbe{}
	r := start(t, clk, p, "ten_a", "ten_b")
	clk.Advance(59 * time.Second)
	if n := p.count(); n != 0 {
		t.Fatalf("%d sweeps before the interval", n)
	}
	clk.Advance(time.Second)
	waitFor(t, func() bool { return p.count() == 2 && clk.Pending() == 1 }, "the first round")
	clk.Advance(time.Minute)
	waitFor(t, func() bool { return p.count() == 4 && clk.Pending() == 1 }, "the second round")
	p.mu.Lock()
	got := append([]string(nil), p.swept...)
	allDeadlines := true
	for _, d := range p.deadline {
		allDeadlines = allDeadlines && d
	}
	p.mu.Unlock()
	if got[0] != "ten_a" || got[1] != "ten_b" || got[2] != "ten_a" || got[3] != "ten_b" {
		t.Fatalf("swept %v, want each tenant in order, each round", got)
	}
	if !allDeadlines {
		t.Fatal("a sweep ran with no deadline on its context: the writer refuses one")
	}
	r.cancel()
	if err := <-r.done; err != nil {
		t.Fatalf("Run after a cancel = %v, want nil", err)
	}
}

func TestTheSweepLoopStopsWhenItsContextIsCancelledAndSweepsNoMore(t *testing.T) {
	clk, p := clock.NewManual(sweepStart), &sweepProbe{}
	r := start(t, clk, p, "ten_a")
	r.cancel()
	if err := <-r.done; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	clk.Advance(time.Hour)
	if n := p.count(); n != 0 {
		t.Fatalf("%d sweeps after the loop was stopped", n)
	}
}

func TestASweepThatFailsIsReportedAndDoesNotStopTheLoopOrTheOtherTenants(t *testing.T) {
	clk, p := clock.NewManual(sweepStart), &sweepProbe{fail: map[string]error{"ten_a": errors.New("synthetic: the database refused")}}
	r := start(t, clk, p, "ten_a", "ten_b")
	clk.Advance(time.Minute)
	waitFor(t, func() bool { return p.count() == 2 && clk.Pending() == 1 }, "the first round")
	clk.Advance(time.Minute)
	waitFor(t, func() bool { return p.count() == 4 && clk.Pending() == 1 }, "the second round")
	p.mu.Lock()
	errs := append([]string(nil), p.errs...)
	p.mu.Unlock()
	if len(errs) != 2 || errs[0] != "ten_a" || errs[1] != "ten_a" {
		t.Fatalf("errors reported for %v, want ten_a each round and no other", errs)
	}
	r.cancel()
	<-r.done
}

func TestTheSweepLoopRefusesAConfigurationThatHasNoSafeValue(t *testing.T) {
	ok := func() postremedy.Sweeper {
		p := &sweepProbe{}
		return postremedy.Sweeper{Clock: clock.NewManual(sweepStart), Every: time.Minute, Timeout: time.Second, Tenants: []string{"ten_a"}, Sweep: p.sweep, OnError: p.onError}
	}
	cases := map[string]func(*postremedy.Sweeper){
		"no clock":          func(s *postremedy.Sweeper) { s.Clock = nil },
		"no interval":       func(s *postremedy.Sweeper) { s.Every = 0 },
		"negative interval": func(s *postremedy.Sweeper) { s.Every = -time.Second },
		"no timeout":        func(s *postremedy.Sweeper) { s.Timeout = 0 },
		"no tenants":        func(s *postremedy.Sweeper) { s.Tenants = nil },
		"no sweep":          func(s *postremedy.Sweeper) { s.Sweep = nil },
		"no error handler":  func(s *postremedy.Sweeper) { s.OnError = nil },
	}
	for name, mutate := range cases {
		s := ok()
		mutate(&s)
		if err := s.Run(context.Background()); !errors.Is(err, postremedy.ErrConfig) {
			t.Errorf("%s: Run = %v, want ErrConfig", name, err)
		}
	}
}
