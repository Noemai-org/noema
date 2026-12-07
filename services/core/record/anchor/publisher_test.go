package anchor

// REQ-AUD-007: scheduled and run-boundary anchors, a missed anchor is alerted and retried and never reported as anchored (SEC-14 A6),
// the anchor-outage test. INV-21 (time only through the clock). SYNTHETIC data.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type rig struct {
	f   *fakeS3
	h   *fakeHeads
	a   *fakeAlerts
	m   *fakeMetrics
	w   *waits
	clk *clock.Manual
	p   *Publisher
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{f: newFakeS3(t), h: &fakeHeads{heads: map[string]Head{testTenant: {Seq: 7, Hash: hash(7)}}}, a: &fakeAlerts{}, m: &fakeMetrics{}, w: &waits{}, clk: clock.NewManual(testStart())}
	r.p = &Publisher{Heads: r.h, Store: r.f.writer(t, r.clk), Clock: r.clk, Alerts: r.a, Metrics: r.m, Config: testConfig, Wait: r.w.wait}
	return r
}

func TestPublishStoresTheHeadWithTheClocksTimeAndReturnsTheVersion(t *testing.T) {
	r := newRig(t)
	got, err := r.p.Publish(tctx(t), testTenant, KindScheduled, "")
	if err != nil {
		t.Fatal(err)
	}
	want := Document{Version: DocumentVersion, TenantID: testTenant, Seq: 7, HeadHash: hash(7), Kind: KindScheduled, AnchoredAt: "2026-12-02T08:00:00Z"}
	if got.Document != want || got.Key != want.Key() || got.VersionID != "v1" {
		t.Fatalf("published %+v", got)
	}
	if r.f.count() != 1 || r.m.counts["SCHEDULED/ANCHORED"] != 1 || len(r.a.missed) != 0 || len(r.w.ds) != 0 {
		t.Fatalf("store %d metrics %v alerts %v waits %v", r.f.count(), r.m.counts, r.a.missed, r.w.ds)
	}
	canon, _ := want.Canonical()
	if string(r.f.objects[0].body) != string(canon) || r.f.objects[0].key != want.Key() {
		t.Fatalf("stored %q at %q", r.f.objects[0].body, r.f.objects[0].key)
	}
}

func TestRunBoundaryAnchorCarriesTheRunID(t *testing.T) {
	r := newRig(t)
	got, err := r.p.Publish(tctx(t), testTenant, KindRunBoundary, "run-9")
	if err != nil || got.Document.Kind != KindRunBoundary || got.Document.RunID != "run-9" || !strings.HasSuffix(got.Key, "-RUN_BOUNDARY-run-9.json") {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := r.p.Publish(tctx(t), testTenant, KindRunBoundary, ""); err == nil {
		t.Fatal("a run boundary with no run ID was anchored")
	}
	if _, err := r.p.Publish(tctx(t), testTenant, KindScheduled, "run-9"); err == nil {
		t.Fatal("a scheduled anchor with a run ID was made")
	}
	if r.f.count() != 1 {
		t.Fatalf("stored %d", r.f.count())
	}
}

func TestATenantThatNeverWroteHasNothingToAnchor(t *testing.T) {
	r := newRig(t)
	_, err := r.p.Publish(tctx(t), "ten_Nowrites", KindScheduled, "")
	if !errors.Is(err, ErrNoHead) || r.f.count() != 0 || len(r.a.missed) != 0 {
		t.Fatalf("err %v stored %d alerts %v", err, r.f.count(), r.a.missed)
	}
}

func TestAMissedAnchorIsRetriedWithBackoffAndThenStored(t *testing.T) {
	r := newRig(t)
	r.f.failPuts = 2
	got, err := r.p.Publish(tctx(t), testTenant, KindScheduled, "")
	if err != nil || got.VersionID == "" || r.f.count() != 1 {
		t.Fatalf("err %v stored %d", err, r.f.count())
	}
	if r.f.puts != 3 {
		t.Fatalf("puts %d", r.f.puts)
	}
	if len(r.w.ds) != 2 || r.w.ds[0] != time.Second || r.w.ds[1] != 2*time.Second {
		t.Fatalf("backoff %v", r.w.ds)
	}
	if len(r.a.missed) != 0 || r.m.counts["SCHEDULED/ANCHORED"] != 1 {
		t.Fatalf("a recovered anchor raised %v %v", r.a.missed, r.m.counts)
	}
}

func TestBackoffIsCappedAtTheMaximum(t *testing.T) {
	r := newRig(t)
	r.p.Config.Attempts = 6
	r.f.failPuts = 5
	if _, err := r.p.Publish(tctx(t), testTenant, KindScheduled, ""); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 3 * time.Second, 3 * time.Second}
	if len(r.w.ds) != len(want) {
		t.Fatalf("backoff %v", r.w.ds)
	}
	for i := range want {
		if r.w.ds[i] != want[i] {
			t.Fatalf("backoff %v, want %v", r.w.ds, want)
		}
	}
}

func TestAnchorOutageIsAlertedCountedAndNeverReportedAsAnchored(t *testing.T) {
	r := newRig(t)
	r.f.failPuts = 100
	got, err := r.p.Publish(tctx(t), testTenant, KindRunBoundary, "run-3")
	if !errors.Is(err, ErrMissed) {
		t.Fatalf("err %v", err)
	}
	if got != (Published{}) {
		t.Fatalf("a missed anchor was returned as published: %+v", got)
	}
	if r.f.puts != testConfig.Attempts || r.f.count() != 0 {
		t.Fatalf("puts %d stored %d", r.f.puts, r.f.count())
	}
	if len(r.a.missed) != 1 || r.a.missed[0] != (Missed{TenantID: testTenant, Seq: 7, Kind: KindRunBoundary, Attempts: testConfig.Attempts}) {
		t.Fatalf("alerts %+v", r.a.missed)
	}
	if r.m.counts["RUN_BOUNDARY/MISSED"] != 1 || r.m.counts["RUN_BOUNDARY/ANCHORED"] != 0 {
		t.Fatalf("metrics %v", r.m.counts)
	}
	if strings.Contains(err.Error(), "ServiceUnavailable") {
		t.Fatalf("store text leaked into the error: %v", err)
	}
}

func TestAMissedAnchorWithAFailedAlertReturnsBothErrors(t *testing.T) {
	r := newRig(t)
	r.f.failPuts = 100
	r.a.err = errors.New("pager down")
	_, err := r.p.Publish(tctx(t), testTenant, KindScheduled, "")
	if !errors.Is(err, ErrMissed) || !strings.Contains(err.Error(), "pager down") {
		t.Fatalf("err %v", err)
	}
}

func TestAStoreAnswerWithoutAVersionIsAMissedAnchor(t *testing.T) {
	r := newRig(t)
	r.f.noVersion = true
	if _, err := r.p.Publish(tctx(t), testTenant, KindScheduled, ""); !errors.Is(err, ErrMissed) || len(r.a.missed) != 1 {
		t.Fatalf("err %v alerts %v", err, r.a.missed)
	}
}

func TestAHeadThatCannotBeReadIsAMissedAnchor(t *testing.T) {
	r := newRig(t)
	r.h.err = errors.New("database down")
	if _, err := r.p.Publish(tctx(t), testTenant, KindScheduled, ""); !errors.Is(err, ErrMissed) || len(r.a.missed) != 1 || r.f.count() != 0 {
		t.Fatalf("err %v alerts %v", err, r.a.missed)
	}
}

func TestACancelledContextStopsTheRetries(t *testing.T) {
	r := newRig(t)
	r.f.failPuts = 100
	ctx, cancel := context.WithCancel(tctx(t))
	r.p.Wait = func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	_, err := r.p.Publish(ctx, testTenant, KindScheduled, "")
	if !errors.Is(err, ErrMissed) || !errors.Is(err, context.Canceled) || r.f.puts != 1 {
		t.Fatalf("err %v puts %d", err, r.f.puts)
	}
}

func TestTickAnchorsEveryTenantAndAMissedOneDoesNotStopTheOthers(t *testing.T) {
	r := newRig(t)
	r.h.heads["ten_Bbbb2222"] = Head{Seq: 3, Hash: hash(3)}
	r.h.heads["ten_Cccc3333"] = Head{Seq: 9, Hash: hash(9)}
	r.f.failPuts = 0
	got, err := r.p.Tick(tctx(t))
	if err != nil || len(got) != 3 || r.f.count() != 3 {
		t.Fatalf("err %v published %d stored %d", err, len(got), r.f.count())
	}
	for _, p := range got {
		if p.Document.Kind != KindScheduled {
			t.Fatalf("kind %s", p.Document.Kind)
		}
	}
	r.p.Config.Attempts = 1
	r.f.failPuts = 1
	got, err = r.p.Tick(tctx(t))
	if !errors.Is(err, ErrMissed) || len(got) != 2 || len(r.a.missed) != 1 {
		t.Fatalf("err %v published %d alerts %v", err, len(got), r.a.missed)
	}
}

func TestRunTicksOnTheIntervalUntilTheContextEnds(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(tctx(t))
	n := 0
	r.p.Wait = func(_ context.Context, d time.Duration) error {
		if d != testConfig.Interval {
			t.Fatalf("waited %v, want the interval", d)
		}
		n++
		if n == 3 {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	if err := r.p.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if r.f.count() != 3 {
		t.Fatalf("anchors %d, want one per tick", r.f.count())
	}
}

func TestConfigNeedsEveryField(t *testing.T) {
	if err := testConfig.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*Config){
		"interval":  func(c *Config) { c.Interval = 0 },
		"attempts":  func(c *Config) { c.Attempts = 0 },
		"timeout":   func(c *Config) { c.AttemptTimeout = 0 },
		"backoff":   func(c *Config) { c.Backoff = 0 },
		"max":       func(c *Config) { c.MaxBackoff = 0 },
		"max<first": func(c *Config) { c.MaxBackoff = c.Backoff / 2 },
		"negative":  func(c *Config) { c.Interval = -time.Second },
	} {
		t.Run(name, func(t *testing.T) {
			c := testConfig
			mut(&c)
			if c.Validate() == nil {
				t.Fatal("accepted")
			}
			r := newRig(t)
			r.p.Config = c
			if _, err := r.p.Publish(tctx(t), testTenant, KindScheduled, ""); err == nil || r.f.count() != 0 {
				t.Fatal("published with a bad configuration")
			}
		})
	}
}

func TestPublisherNeedsItsPartsAndAWait(t *testing.T) {
	r := newRig(t)
	for name, mut := range map[string]func(*Publisher){
		"heads":   func(p *Publisher) { p.Heads = nil },
		"store":   func(p *Publisher) { p.Store = nil },
		"clock":   func(p *Publisher) { p.Clock = nil },
		"alerts":  func(p *Publisher) { p.Alerts = nil },
		"metrics": func(p *Publisher) { p.Metrics = nil },
		"wait":    func(p *Publisher) { p.Wait = nil },
	} {
		t.Run(name, func(t *testing.T) {
			p := *r.p
			mut(&p)
			if _, err := p.Publish(tctx(t), testTenant, KindScheduled, ""); err == nil {
				t.Fatal("published without " + name)
			}
		})
	}
}

func TestPublishNeedsADeadline(t *testing.T) {
	r := newRig(t)
	if _, err := r.p.Publish(context.Background(), testTenant, KindScheduled, ""); err == nil || r.f.count() != 0 {
		t.Fatal("a context with no deadline was accepted")
	}
}

func TestSleepWaitsOrEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(tctx(t))
	cancel()
	if err := Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if err := Sleep(tctx(t), time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func TestTickWhenTheTenantsCannotBeListedRaisesTheAlertForAllTenants(t *testing.T) {
	r := newRig(t)
	r.h.err = errors.New("database down")
	got, err := r.p.Tick(tctx(t))
	if !errors.Is(err, ErrMissed) || len(got) != 0 || r.f.count() != 0 {
		t.Fatalf("err %v published %d stored %d", err, len(got), r.f.count())
	}
	if len(r.a.missed) != 1 || r.a.missed[0] != (Missed{Kind: KindScheduled}) || r.m.counts["SCHEDULED/MISSED"] != 1 {
		t.Fatalf("alerts %+v metrics %v", r.a.missed, r.m.counts)
	}
}

func TestRunKeepsTickingAfterATickThatMissed(t *testing.T) {
	r := newRig(t)
	r.h.err = errors.New("database down")
	ctx, cancel := context.WithCancel(tctx(t))
	n := 0
	r.p.Wait = func(context.Context, time.Duration) error {
		if n++; n == 3 {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	if err := r.p.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if len(r.a.missed) != 3 {
		t.Fatalf("alerts %d, want one per tick", len(r.a.missed))
	}
}

// emptyReceipt is a Putter that answers success with no version ID.
type emptyReceipt struct{}

func (emptyReceipt) Put(context.Context, string, []byte) (Receipt, error) { return Receipt{}, nil }

func TestAPutterThatReturnsNoVersionIDHasNotAnchored(t *testing.T) {
	r := newRig(t)
	r.p.Store = emptyReceipt{}
	if got, err := r.p.Publish(tctx(t), testTenant, KindScheduled, ""); !errors.Is(err, ErrMissed) || got != (Published{}) || len(r.a.missed) != 1 {
		t.Fatalf("err %v got %+v alerts %v", err, got, r.a.missed)
	}
}

// phantomHeads lists a tenant that has never written.
type phantomHeads struct{ fakeHeads }

func (p *phantomHeads) Tenants(ctx context.Context) ([]string, error) {
	ids, err := p.fakeHeads.Tenants(ctx)
	return append(ids, "ten_Phantom1"), err
}

func TestTickSkipsATenantThatNeverWroteWithoutAnAlert(t *testing.T) {
	r := newRig(t)
	r.p.Heads = &phantomHeads{fakeHeads: *r.h}
	got, err := r.p.Tick(tctx(t))
	if err != nil || len(got) != 1 || len(r.a.missed) != 0 {
		t.Fatalf("err %v published %d alerts %v", err, len(got), r.a.missed)
	}
}

// SR finding on noema#1153 (REQ-REC-007, SEC-14 A6): Run refuses an interval that is zero or below before it ticks, and does not loop on it.
func TestRunRefusesAnIntervalOfZeroOrBelowWithoutTicking(t *testing.T) {
	for _, iv := range []time.Duration{0, -time.Second} {
		r := newRig(t)
		r.p.Config.Interval = iv
		ctx, cancel := context.WithCancel(tctx(t))
		waited := 0
		r.p.Wait = func(context.Context, time.Duration) error {
			if waited++; waited == 3 {
				cancel()
				return ctx.Err()
			}
			return nil
		}
		err := r.p.Run(ctx)
		if err == nil || errors.Is(err, context.Canceled) || waited != 0 || r.f.count() != 0 {
			t.Fatalf("interval %v: err %v waited %d anchors %d, want a refusal before any tick", iv, err, waited, r.f.count())
		}
	}
}

// SR finding on noema#1153: a tick that cannot run at all (a publisher that is not ready) is not a missed anchor, and Run does not discard its error and wait for the next tick.
func TestRunReturnsATickErrorThatIsNotAMissedAnchor(t *testing.T) {
	r := newRig(t)
	r.p.Store = nil
	ctx, cancel := context.WithCancel(tctx(t))
	waited := 0
	r.p.Wait = func(context.Context, time.Duration) error {
		if waited++; waited == 3 {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	err := r.p.Run(ctx)
	if err == nil || errors.Is(err, ErrMissed) || errors.Is(err, context.Canceled) || waited != 0 {
		t.Fatalf("err %v waited %d, want the readiness error and no wait", err, waited)
	}
}

// SR finding on noema#1153: the missed anchors of a run are not lost when the run ends; the final error carries them together with the reason the run ended.
func TestRunEndsWithTheMissedAnchorsAndTheReasonItEnded(t *testing.T) {
	r := newRig(t)
	r.h.err = errors.New("database down")
	ctx, cancel := context.WithCancel(tctx(t))
	n := 0
	r.p.Wait = func(context.Context, time.Duration) error {
		if n++; n == 2 {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	err := r.p.Run(ctx)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrMissed) {
		t.Fatalf("err %v, want both the end of the run and the missed anchors", err)
	}
}
