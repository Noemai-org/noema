package main

// EXE-02 follow-up, A2030 (REQ-EXE-006, REQ-OPS-003; INV-07, INV-12, AGENT-07, AGENT-13, AGENT-16): the composition calls the Execution sweeper. The interval and the deadline are
// REQUIRED settings with no default: with the Execution side built and one missing, /readyz names it and no loop runs; one that is present and invalid stops the process, naming the
// setting and never its value. The minimum age of an attempt is the side's own required Execute timeout. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type recoverFake struct {
	mu      sync.Mutex
	calls   []string
	minAges []time.Duration
	left    []time.Duration
	written int
	err     error
}

func (f *recoverFake) RecoverAged(ctx context.Context, tenant string, minAge time.Duration) (int, error) {
	d, _ := ctx.Deadline()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, tenant)
	f.minAges = append(f.minAges, minAge)
	f.left = append(f.left, d.Sub(clock.System{}.Now()))
	return f.written, f.err
}

func (f *recoverFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func sideWith(execute time.Duration, tenants ...string) *executionSide {
	s := &executionSide{ExecuteTimeout: execute, Controllers: map[string]*controller.Controller{}}
	for _, t := range tenants {
		s.Controllers[t] = &controller.Controller{}
	}
	return s
}

func recEnv(m map[string]string) Env { return mcEnvOf(envMap(m)) }

// AGENT-16: with the side built, each missing setting is a named gap, in a fixed order, and nothing runs.
func TestTheExecutionSweeperSettingsAreRequiredAndNamedWhenMissing(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"both missing":     {map[string]string{}, []string{"execution recovery: " + EnvExecutionRecoverIntervalMS + " missing", "execution recovery: " + EnvExecutionRecoverTimeoutMS + " missing"}},
		"interval missing": {map[string]string{EnvExecutionRecoverTimeoutMS: "5000"}, []string{"execution recovery: " + EnvExecutionRecoverIntervalMS + " missing"}},
		"timeout missing":  {map[string]string{EnvExecutionRecoverIntervalMS: "60000"}, []string{"execution recovery: " + EnvExecutionRecoverTimeoutMS + " missing"}},
	} {
		t.Run(name, func(t *testing.T) {
			rec, gaps, closeRec, err := buildExecutionRecovery(t.Context(), recEnv(c.env), clk, sideWith(10*time.Second, "ten_aa"), discardLog())
			defer closeRec()
			if err != nil || rec != nil {
				t.Fatalf("(%v, %v); want no loop and no error", rec, err)
			}
			if strings.Join(gaps, "|") != strings.Join(c.want, "|") {
				t.Errorf("gaps %q; want %q", gaps, c.want)
			}
		})
	}
}

// With no Execution side (not configured, or with gaps of its own) there is nothing to sweep and no gap of this one; the side's own gaps already say why.
func TestNoExecutionSideMeansNoSweeperAndNoGapOfItsOwn(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	for name, side := range map[string]*executionSide{"nil": nil, "no controllers": {}} {
		rec, gaps, closeRec, err := buildExecutionRecovery(t.Context(), recEnv(nil), clk, side, discardLog())
		closeRec()
		if rec != nil || len(gaps) != 0 || err != nil {
			t.Errorf("%s: (%v, %q, %v); want nothing", name, rec, gaps, err)
		}
	}
}

// AGENT-13: a setting that is present and not a positive whole number of milliseconds stops the process; the error names the setting and never echoes the value.
func TestAnInvalidSweeperSettingNamesTheSettingAndNeverTheValue(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	for _, bad := range []string{"0", "-5", "abc", "1.5", "99999999999999999999", " 7", "6000x"} {
		for _, name := range []string{EnvExecutionRecoverIntervalMS, EnvExecutionRecoverTimeoutMS} {
			env := map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000"}
			env[name] = bad
			for label, side := range map[string]*executionSide{"built": sideWith(time.Second, "ten_aa"), "not built": nil} {
				_, _, closeRec, err := buildExecutionRecovery(t.Context(), recEnv(env), clk, side, discardLog())
				closeRec()
				if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
					t.Errorf("%s=%q (side %s): error %v; want one naming the setting and not the value", name, bad, label, err)
				}
			}
		}
	}
}

// The side's Execute timeout is the minimum age; without it the loop is not built (a loop with a guessed age would be an invented limit).
func TestASideWithNoExecuteTimeoutBuildsNoSweeper(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	env := map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000"}
	rec, gaps, closeRec, err := buildExecutionRecovery(t.Context(), recEnv(env), clk, sideWith(0, "ten_aa"), discardLog())
	closeRec()
	if rec != nil || err != nil || len(gaps) != 1 || !strings.HasPrefix(gaps[0], "execution recovery:") {
		t.Errorf("(%v, %q, %v); want no loop and one gap of this component", rec, gaps, err)
	}
}

// INV-12, EC-E09: the loop sweeps each tenant through that tenant's own sweeper, at the settings' interval, under the settings' deadline, for attempts at least the Execute timeout old;
// it logs what it wrote (tenant and count) and, for a failure, the class of the error and never its text (AGENT-13); closing stops it.
func TestTheStartedSweeperUsesTheSettingsAndLogsWithoutTheErrorText(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	a, b := &recoverFake{written: 2}, &recoverFake{err: errors.New("secret-looking text 4111111111111111")}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&lockedWriter{w: &buf}, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Time(slog.TimeKey, clk.Now()) // A2280: the line is stamped from the test's fixed clock, not the wall clock
		}
		return a
	}}))
	rec, closeRec, err := startExecutionRecovery(t.Context(), time.Minute, 5*time.Second, 10*time.Second, clk, map[string]controller.Recoverer{"ten_aa": a, "ten_bb": b}, logger)
	if err != nil || rec == nil {
		t.Fatalf("(%v, %v)", rec, err)
	}
	for i := 0; i < 2000 && clk.Pending() == 0; i++ {
		time.Sleep(time.Millisecond)
	}
	clk.Advance(time.Minute - time.Nanosecond)
	time.Sleep(20 * time.Millisecond)
	if a.count() != 0 {
		t.Fatal("a round ran before the interval")
	}
	clk.Advance(time.Nanosecond)
	for i := 0; i < 3000 && (a.count() < 1 || b.count() < 1); i++ {
		time.Sleep(time.Millisecond)
	}
	closeRec()
	closeRec() // safe twice
	for _, f := range []*recoverFake{a, b} {
		if f.count() != 1 || f.minAges[0] != 10*time.Second || f.left[0] <= 0 || f.left[0] > 5*time.Second {
			t.Errorf("calls %d, minimum age %v, deadline left %v; want one call, 10s and at most 5s", f.count(), f.minAges, f.left)
		}
	}
	out := buf.String()
	if !strings.Contains(out, "ten_aa") || !strings.Contains(out, `"written":2`) {
		t.Errorf("the log does not name the tenant and the count written: %s", out)
	}
	if leak := sweeperLogLeak(t, out); leak != "" {
		t.Errorf("the log carries the error text in %s: %s", leak, out)
	}
	if !strings.Contains(out, "ten_bb") {
		t.Errorf("the failed sweep of ten_bb is not logged: %s", out)
	}
}

type lockedWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// An incomplete loop is refused at the build, never started with a guess.
func TestAStartWithoutARequiredPartIsRefused(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	ok := map[string]controller.Recoverer{"ten_aa": &recoverFake{}}
	for name, c := range map[string]func() (*executionRecovery, func(), error){
		"no interval": func() (*executionRecovery, func(), error) {
			return startExecutionRecovery(t.Context(), 0, time.Second, time.Second, clk, ok, discardLog())
		},
		"no deadline": func() (*executionRecovery, func(), error) {
			return startExecutionRecovery(t.Context(), time.Second, 0, time.Second, clk, ok, discardLog())
		},
		"no min age": func() (*executionRecovery, func(), error) {
			return startExecutionRecovery(t.Context(), time.Second, time.Second, 0, clk, ok, discardLog())
		},
		"no recoverers": func() (*executionRecovery, func(), error) {
			return startExecutionRecovery(t.Context(), time.Second, time.Second, time.Second, clk, nil, discardLog())
		},
		"no logger": func() (*executionRecovery, func(), error) {
			return startExecutionRecovery(t.Context(), time.Second, time.Second, time.Second, clk, ok, nil)
		},
	} {
		rec, closeRec, err := c()
		if closeRec != nil {
			closeRec()
		}
		if rec != nil || err == nil {
			t.Errorf("%s: (%v, %v); want a refusal", name, rec, err)
		}
	}
}

// INV-07: the minimum age of the sweeper is the side's own Execute timeout, whatever the interval and the deadline are; no other number is invented.
func TestTheMinimumAgeIsTheSidesExecuteTimeout(t *testing.T) {
	env := recEnv(map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000"})
	plan, gaps, err := executionRecoveryPlan(env, sideWith(17*time.Second, "ten_aa"))
	if err != nil || len(gaps) != 0 || plan == nil {
		t.Fatalf("(%v, %q, %v)", plan, gaps, err)
	}
	if plan.minAge != 17*time.Second || plan.every != time.Minute || plan.timeout != 5*time.Second {
		t.Errorf("plan %+v; want minimum age 17s, interval 1m, deadline 5s", *plan)
	}
}

// INV-07, EC-E09, REQ-EXE-006 (SR and EL findings on noema#1748): a write dispatched by a workflow activity is bounded by the activity timeout, which may exceed the Execute timeout, so the
// sweeper's minimum age is the larger of the two; it never writes OUTCOME_UNKNOWN over an attempt a live activity still holds. No number is invented: both are the operator's settings.
func TestTheMinimumAgeCoversTheActivityTimeoutWhenTheWorkerIsConfigured(t *testing.T) {
	base := map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000"}
	for name, c := range map[string]struct {
		activity string
		want     time.Duration
	}{
		"activity timeout longer than Execute":  {"45000", 45 * time.Second},
		"activity timeout shorter than Execute": {"9000", 17 * time.Second},
		"activity timeout equal to Execute":     {"17000", 17 * time.Second},
		"no worker configured":                  {"", 17 * time.Second},
	} {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		if c.activity != "" {
			m[EnvTemporalActivityTimeout] = c.activity
		}
		plan, gaps, err := executionRecoveryPlan(recEnv(m), sideWith(17*time.Second, "ten_aa"))
		if err != nil || len(gaps) != 0 || plan == nil {
			t.Fatalf("%s: (%v, %q, %v)", name, plan, gaps, err)
		}
		if plan.minAge != c.want {
			t.Errorf("%s: minimum age %v; want %v", name, plan.minAge, c.want)
		}
	}
}

// A malformed activity timeout is an error that names the setting and never its value (AGENT-13), whether or not a side exists.
func TestAMalformedActivityTimeoutIsRefusedByName(t *testing.T) {
	env := recEnv(map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000", EnvTemporalActivityTimeout: "9x9"})
	_, _, err := executionRecoveryPlan(env, sideWith(17*time.Second, "ten_aa"))
	if err == nil || !strings.Contains(err.Error(), EnvTemporalActivityTimeout) || strings.Contains(err.Error(), "9x9") {
		t.Errorf("error %v; want one that names the setting and not its value", err)
	}
}

// sweeperLogLeak names the place in the sweeper's log where the recoverer's error text appears, or "" when it does not (AGENT-13: an error is logged by kind, never by text).
func sweeperLogLeak(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatalf("a log line is not JSON: %q", line)
		}
		for k, v := range fields {
			if k == slog.TimeKey {
				continue // the time is the handler's stamp, never the error
			}
			if text := fmt.Sprint(v); strings.Contains(text, "secret-looking") || strings.Contains(text, "4111") {
				return "the field " + k
			}
		}
	}
	return ""
}

// A2280: the leak check reads the logged fields, not the whole line, so a timestamp that holds a card-like run of digits is not a leak. The line is stamped with a fixed time.
func TestTheSweeperLeakCheckDoesNotReadTheTimestamp(t *testing.T) {
	var buf bytes.Buffer
	stamp := time.Date(2026, 12, 24, 9, 0, 0, 411100000, time.UTC) // .4111: a card-like run inside the time field only
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Time(slog.TimeKey, stamp)
		}
		return a
	}}))
	logger.Warn("execution recovery failed for a tenant", "tenant_id", "ten_bb", "error_kind", "RECOVERY_FAILED")
	if !strings.Contains(buf.String(), "4111") {
		t.Fatalf("the fixture does not hold the run it tests: %s", buf.String())
	}
	if leak := sweeperLogLeak(t, buf.String()); leak != "" {
		t.Fatalf("a timestamp was read as a leak (%s): %s", leak, buf.String())
	}
	logger.Warn("execution recovery failed for a tenant", "tenant_id", "ten_bb", "error", "secret-looking text 4111111111111111")
	if sweeperLogLeak(t, buf.String()) == "" {
		t.Fatal("an error text in a field was not found")
	}
}
