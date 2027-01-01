package main

// OBS-06 · REQ-OBS-002 (the Record append is timed), REQ-AUD-001 (an append behaves the same whatever its observer does), AGENT-16 (no value of ours: the bound is the Founder's), AGENT-21.
//
// EL's P2 on noema#1630: the append observer runs inside Append, under the head lock. Its bound is NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS: required before the timing starts, no default in code, a
// pack or a Compose file of this change. Without it the append timing does not start (the stage stays empty and one fixed line is logged); an invalid value stops the process. SYNTHETIC clock.

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func envOf(m map[string]string) Env { return Env{Getenv: func(k string) string { return m[k] }} }

func TestTheAppendObserverBoundIsReadFromItsSettingAndHasNoDefault(t *testing.T) {
	if EnvMetricsAppendObserveBound != "NOEMA_METRICS_APPEND_OBSERVE_BOUND_MS" {
		t.Fatalf("the setting is %q", EnvMetricsAppendObserveBound)
	}
	if d, on, err := appendObserveBound(envOf(nil)); d != 0 || on || err != nil {
		t.Fatalf("an unset setting read as (%v, %v, %v); want it absent", d, on, err)
	}
	if d, on, err := appendObserveBound(Env{}); d != 0 || on || err != nil {
		t.Fatalf("an environment with no Getenv read as (%v, %v, %v); want absent", d, on, err)
	}
	if d, on, err := appendObserveBound(envOf(map[string]string{EnvMetricsAppendObserveBound: "250"})); d != 250*time.Millisecond || !on || err != nil {
		t.Fatalf("250 read as (%v, %v, %v)", d, on, err)
	}
	for _, bad := range []string{"0", "-5", "abc", "1.5", " 5", "5ms", "99999999999999"} {
		_, _, err := appendObserveBound(envOf(map[string]string{EnvMetricsAppendObserveBound: bad}))
		if err == nil {
			t.Errorf("%q was accepted as a bound", bad)
			continue
		}
		if !strings.Contains(err.Error(), EnvMetricsAppendObserveBound) || strings.Contains(err.Error(), bad) && len(bad) > 3 {
			t.Errorf("the refusal of %q must name the setting and never echo the value: %v", bad, err)
		}
	}
}

func TestWithoutTheBoundTheAppendTimingDoesNotStartAndOneFixedLineSaysWhy(t *testing.T) {
	o, _ := newObs(t)
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	if err := configureAppendObserver(envOf(nil), o, logger); err != nil {
		t.Fatalf("an unset bound stopped the process: %v", err)
	}
	if a := o.appender(&chain.Appender{}); a.Observe != nil {
		t.Fatal("an appender was given an observer with no bound")
	}
	if got := strings.Count(buf.String(), "\n"); got != 1 || !strings.Contains(buf.String(), EnvMetricsAppendObserveBound) || !strings.Contains(buf.String(), "no default") {
		t.Fatalf("want one fixed line naming the setting; got %q", buf.String())
	}
}

func TestAnInvalidBoundStopsTheProcessAndStartsNothing(t *testing.T) {
	o, _ := newObs(t)
	err := configureAppendObserver(envOf(map[string]string{EnvMetricsAppendObserveBound: "0"}), o, nil)
	if err == nil || !strings.Contains(err.Error(), EnvMetricsAppendObserveBound) {
		t.Fatalf("a bound of 0 gave %v", err)
	}
	if a := o.appender(&chain.Appender{}); a.Observe != nil {
		t.Fatal("an observer was set after a refused bound")
	}
}

func TestAGivenBoundGivesEveryAppenderTheSameBoundedObserverThatFeedsTheStage(t *testing.T) {
	o, _ := newObs(t)
	if err := configureAppendObserver(envOf(map[string]string{EnvMetricsAppendObserveBound: "50"}), o, nil); err != nil {
		t.Fatal(err)
	}
	a, b := o.appender(&chain.Appender{}), o.appender(&chain.Appender{})
	if a.Observe == nil || a.Observe != b.Observe {
		t.Fatal("the appenders must share one observer, so that one stuck call blocks no other goroutine")
	}
	a.Observe.Report(12 * time.Millisecond)
	settleCount(t, o, stageRecordAppend, 1)
}

func TestTheCompositionConfiguresTheAppendObserverBeforeItBuildsAnyComponent(t *testing.T) {
	src, err := os.ReadFile("compose.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	call, build := strings.Index(text, "configureAppendObserver(env, d.Obs"), strings.Index(text, "buildComponentsWith(ctx, env, clk, ids, logger, d)")
	if call < 0 || build < 0 || call > build {
		t.Fatalf("newProcess must configure the append observer (%d) before it builds the components (%d)", call, build)
	}
}

func settleCount(t *testing.T, o *obsMetrics, stage string, want uint64) {
	t.Helper()
	for i := 0; i < 2000; i++ {
		if countOf(t, o, stage) == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s count is %d, want %d", stage, countOf(t, o, stage), want)
}
