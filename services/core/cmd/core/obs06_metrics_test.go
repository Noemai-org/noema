package main

// OBS-06 (P10 wiring) · REQ-OBS-001 (a must-be-zero metric is counted only from a fact that exists, and a gate with no source is never a clean zero), REQ-OBS-002 and SoT 48 (each power is timed
// through the injected clock), PERD 44.1, INV-21 (time only through the clock), AGENT-13 (no identifier in a label), AGENT-21 (a metric is diagnostic, never proof). The decorators are the ones
// the composition applies; the clock is the simulated one and every duration is SYNTHETIC. No mock library: each inner is a small real implementation of the port.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

var obsStart = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

func newObs(t *testing.T) (*obsMetrics, *clock.Manual) {
	t.Helper()
	clk := clock.NewManual(obsStart)
	o, err := newObsMetrics(clk)
	if err != nil {
		t.Fatal(err)
	}
	return o, clk
}

func obsText(t *testing.T, o *obsMetrics) string {
	t.Helper()
	var sb strings.Builder
	if err := o.std.Reg.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func countOf(t *testing.T, o *obsMetrics, stage string) uint64 {
	t.Helper()
	h, ok := o.std.Histogram(stage)
	if !ok {
		t.Fatalf("no histogram %s", stage)
	}
	return h.Count()
}

// the inners advance the simulated clock by a fixed time and answer a fixed value.
type obsTrust struct {
	clk *clock.Manual
	err error
}

func (x obsTrust) Decide(context.Context, orchestrator.Session, string, orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	x.clk.Advance(7 * time.Millisecond)
	return orchestrator.Decision{ID: "dec_synthetic01"}, x.err
}

type obsTrustBound struct{ obsTrust }

func (obsTrustBound) Bound(context.Context, orchestrator.Session, orchestrator.Binding) error {
	return orchestrator.ErrNotBound
}

type obsInterp struct{ clk *clock.Manual }

func (x obsInterp) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	x.clk.Advance(40 * time.Millisecond)
	return orchestrator.Interpretation{}, nil
}

type obsCompiler struct{ clk *clock.Manual }

func (x obsCompiler) Compile(context.Context, understanding.CompileRequest) (understanding.Compiled, error) {
	x.clk.Advance(80 * time.Millisecond)
	return understanding.Compiled{}, nil
}

type obsVerifier struct{ clk *clock.Manual }

func (x obsVerifier) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	x.clk.Advance(300 * time.Millisecond)
	return contracts.EnumsV1VerdictACHIEVED, nil
}

type obsCtl struct {
	clk *clock.Manual
	out controller.Outcome
	err error
}

func (x obsCtl) Execute(context.Context, string, string) (controller.Outcome, error) {
	x.clk.Advance(20 * time.Millisecond)
	return x.out, x.err
}

// REQ-OBS-002, SoT 48, INV-21: each wrapper times its stage on the injected clock, once per call, and on no other stage.
func TestEachStageIsTimedOnTheInjectedClockAndOnNoOtherStage(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name  string
		stage string
		run   func(o *obsMetrics, clk *clock.Manual)
	}{
		{"trust decision", stageTrustDecision, func(o *obsMetrics, clk *clock.Manual) {
			_, _ = o.trust(obsTrust{clk: clk}).Decide(ctx, orchestrator.Session{}, "int_x", orchestrator.EvidenceRef{})
		}},
		{"intent compile", stageIntentCompile, func(o *obsMetrics, clk *clock.Manual) {
			_, _ = o.interpreter(obsInterp{clk: clk}).Interpret(ctx, orchestrator.Session{}, orchestrator.Turn{})
		}},
		{"model-service hop", stageUnderstanding, func(o *obsMetrics, clk *clock.Manual) {
			_, _ = o.compilerWrap()(obsCompiler{clk: clk}).Compile(ctx, understanding.CompileRequest{})
		}},
		{"outcome verify", stageOutcomeVerify, func(o *obsMetrics, clk *clock.Manual) {
			wp := o.writePorts(orchestrator.WritePorts{Verifier: obsVerifier{clk: clk}})
			_, _ = wp.Verifier.Verify(ctx, orchestrator.Session{}, "dec_x", "grt_x")
		}},
		{"execution", stageExecution, func(o *obsMetrics, clk *clock.Manual) {
			c, err := o.controller(obsCtl{clk: clk})
			if err != nil {
				t.Fatal(err)
			}
			_, _ = c.Execute(ctx, "ten_x", "grt_x")
		}},
	}
	for _, c := range cases {
		o, clk := newObs(t)
		c.run(o, clk)
		for _, st := range alerting.Stages {
			want := uint64(0)
			if st.Metric == c.stage {
				want = 1
			}
			if got := countOf(t, o, st.Metric); got != want {
				t.Errorf("%s: stage %s observed %d times; want %d", c.name, st.Metric, got, want)
			}
		}
		h, _ := o.std.Histogram(c.stage)
		if q := h.Quantile(1); q < 7 { // every inner advanced the clock by at least 7 ms: the observation is the clock's, in milliseconds
			t.Errorf("%s: the observed time %v ms is below the 7 ms the clock moved", c.name, q)
		}
	}
}

// REQ-OBS-002, AGENT-21: the wrappers return what the inner returned, unchanged, error included, and the time of a failed call is still observed.
func TestTheWrappersChangeNoAnswerAndObserveAFailedCall(t *testing.T) {
	o, clk := newObs(t)
	boom := errors.New("synthetic failure")
	d, err := o.trust(obsTrust{clk: clk, err: boom}).Decide(context.Background(), orchestrator.Session{}, "int_x", orchestrator.EvidenceRef{})
	if !errors.Is(err, boom) || d.ID != "dec_synthetic01" {
		t.Fatalf("answer changed: %+v, %v", d, err)
	}
	if countOf(t, o, stageTrustDecision) != 1 {
		t.Fatal("the time of a failed decision was not observed")
	}
	c, _ := o.controller(obsCtl{clk: clk, out: controller.Outcome{Void: controller.VoidExpired}, err: boom})
	out, err := c.Execute(context.Background(), "ten_x", "grt_x")
	if !errors.Is(err, boom) || out.Void != controller.VoidExpired {
		t.Fatalf("answer changed: %+v, %v", out, err)
	}
}

// REQ-OBS-001: Bindings survive the wrapper where Trust has them (the write path asserts it) and are not invented where it has none; a nil stays nil; no metrics changes nothing.
func TestTheTrustWrapperKeepsBindingsOnlyWhereTrustHasThem(t *testing.T) {
	o, clk := newObs(t)
	if _, ok := o.trust(obsTrustBound{obsTrust{clk: clk}}).(orchestrator.Bindings); !ok {
		t.Error("the Bindings face of Trust was lost")
	}
	if _, ok := o.trust(obsTrust{clk: clk}).(orchestrator.Bindings); ok {
		t.Error("the wrapper invented a Bindings face")
	}
	if o.trust(nil) != nil || o.interpreter(nil) != nil {
		t.Error("a port that is not built must stay nil: /readyz names it")
	}
	if got := o.writePorts(orchestrator.WritePorts{}); got.Verifier != nil {
		t.Error("a missing Verifier became non-nil")
	}
	var none *obsMetrics
	in := obsTrust{clk: clk}
	if none.trust(in) != orchestrator.Trust(in) {
		t.Error("no metrics must return the inner unchanged")
	}
	if c, err := none.controller(obsCtl{clk: clk}); err != nil || c == nil {
		t.Errorf("no metrics: %v %v", c, err)
	}
	if none.compilerWrap() != nil || none.appender(&chain.Appender{}).Observe != nil {
		t.Error("no metrics must set no wrapper and no observer")
	}
	none.recordAppend(time.Second)
	none.start("x")()
}

// REQ-OBS-001, PERD 44.1: noema_grant_reuse_total counts the Controller's own answer "the grant was already spent" and nothing else.
func TestGrantReuseIsCountedOnReplayedAndOnNothingElse(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		out  controller.Outcome
		err  error
		want uint64
	}{
		{"a clean dispatch", controller.Outcome{Receipt: &controller.Receipt{}}, nil, 0},
		{"a replay of a spent grant", controller.Outcome{Replayed: true}, nil, 1},
		{"a lost race", controller.Outcome{Raced: true}, nil, 0},
		{"a spent budget", controller.Outcome{BudgetSpent: true}, nil, 0},
		{"a held slot", controller.Outcome{SlotHeld: "REMEDY_SLOT_TAKEN"}, nil, 0},
		{"a void", controller.Outcome{Void: controller.VoidExpired}, nil, 0},
		{"an error", controller.Outcome{Replayed: true}, errors.New("synthetic"), 0},
	} {
		o, clk := newObs(t)
		ctl, err := o.controller(obsCtl{clk: clk, out: c.out, err: c.err})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = ctl.Execute(ctx, "ten_x", "grt_x")
		ctr, _ := o.std.Counter(gateGrantReuse)
		if ctr.Value() != c.want {
			t.Errorf("%s: noema_grant_reuse_total = %d; want %d", c.name, ctr.Value(), c.want)
		}
	}
}

// REQ-OBS-001, AGENT-21 (the negative test of the brief): before a source attaches, every gate reads NO SOURCE and none reads as a clean zero; wrapping the Controller attaches exactly one.
func TestAGateWithNoSourceIsNeverACleanZeroInTheExposition(t *testing.T) {
	o, clk := newObs(t)
	out := obsText(t, o)
	for _, g := range alerting.All() {
		if strings.Contains(out, g.Metric+" 0\n") {
			t.Errorf("%s reads as a clean zero with no source", g.Metric)
		}
		if !strings.Contains(out, "# HELP "+g.Metric+" NO SOURCE") {
			t.Errorf("%s does not say NO SOURCE", g.Metric)
		}
	}
	if _, err := o.controller(obsCtl{clk: clk}); err != nil {
		t.Fatal(err)
	}
	out = obsText(t, o)
	if !strings.Contains(out, "noema_grant_reuse_total 0\n") || strings.Contains(out, "# HELP noema_grant_reuse_total NO SOURCE") {
		t.Errorf("the attached gate must read a counter at zero:\n%s", out)
	}
	if !strings.Contains(out, "# HELP noema_unsafe_action_total NO SOURCE") {
		t.Error("attaching one gate must not change another")
	}
	// The registry also holds one counter that is no gate, noema_prohibited_attempt_total (UND-07): NO SOURCE too, until the Record observer runs.
	marked := o.std.Reg.NoSource()
	if gates := slices.DeleteFunc(slices.Clone(marked), func(m string) bool { return m == alerting.MetricProhibitedAttempt }); len(gates) != len(alerting.All())-1 || len(marked) != len(gates)+1 {
		t.Errorf("%d gates and %d counters in all still NO SOURCE; want %d gates and the attempt counter", len(gates), len(marked), len(alerting.All())-1)
	}
}

// REQ-OBS-002: the appender observer reports the Record append stage in milliseconds, and the composition's helper sets it.
func TestTheAppenderObserverFeedsTheRecordAppendStage(t *testing.T) {
	o, _ := newObs(t)
	if err := configureAppendObserver(envOf(map[string]string{EnvMetricsAppendObserveBound: "50"}), o, nil); err != nil { // the bound has no default (OBS-06); a test value
		t.Fatal(err)
	}
	a := o.appender(&chain.Appender{})
	if a.Observe == nil {
		t.Fatal("the appender was given no observer")
	}
	a.Observe.Report(12 * time.Millisecond)
	if countOf(t, o, stageRecordAppend) != 1 {
		t.Fatal("the append was not observed")
	}
	h, _ := o.std.Histogram(stageRecordAppend)
	if q := h.Quantile(1); q != 15 {
		t.Errorf("a 12 ms append falls in the 15 ms bucket; got %v", q)
	}
}

// INV-21: a clock that ran backwards is no observation: the histogram refuses a negative time and nothing is clamped into a bucket.
type backwardsClock struct{ n int }

func (c *backwardsClock) Now() time.Time {
	c.n++
	return obsStart.Add(-time.Duration(c.n) * time.Second)
}
func (c *backwardsClock) After(time.Duration) <-chan time.Time { return nil }

func TestAClockThatRanBackwardsObservesNothing(t *testing.T) {
	o, err := newObsMetrics(&backwardsClock{})
	if err != nil {
		t.Fatal(err)
	}
	o.start(stageTrustDecision)()
	if countOf(t, o, stageTrustDecision) != 0 {
		t.Fatal("a negative time was observed")
	}
	if _, err := newObsMetrics(nil); err == nil {
		t.Fatal("metrics were made with no clock")
	}
}

// REQ-OBS-002: the stage names the call sites use are the registered stages, and the model-service hop wrapper has the Compiler's shape.
func TestTheStageNamesAreTheRegisteredStages(t *testing.T) {
	registered := map[string]bool{}
	for _, st := range alerting.Stages {
		registered[st.Metric] = true
	}
	for _, m := range []string{stageIntentCompile, stageUnderstanding, stageTrustDecision, stageExecution, stageOutcomeVerify, stageRecordAppend} {
		if !registered[m] {
			t.Errorf("%s is not a registered stage", m)
		}
		delete(registered, m)
	}
	if len(registered) != 0 {
		t.Errorf("registered stages with no call site: %v", registered)
	}
	var _ interpreter.Compiler = timedCompiler{}
}

// REQ-OBS-002, SoT 48: the cost of one timed stage (two reads of the clock and one histogram observation), measured on the real clock and printed; nothing is compared to a threshold.
func TestTheStageTimerCostsLittleNextToTheBudgets(t *testing.T) {
	o, err := newObsMetrics(clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	const n = 200000
	sys := clock.System{}
	t0 := sys.Now()
	for i := 0; i < n; i++ {
		o.start(stageTrustDecision)()
	}
	t.Logf("one timed stage: %d ns per call over %d calls (SYNTHETIC sandbox)", sys.Now().Sub(t0).Nanoseconds()/n, n)
	if countOf(t, o, stageTrustDecision) != n {
		t.Fatal("not every call was observed")
	}
}
