package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// envTestTemporal is the address of a Temporal server. The CI job core-temporal starts one and fails if this test did not pass on it (tools/ci/temporal_gate.py); core.yml has none, so there the test is
// reported as skipped and is no evidence. For a local run: `temporal server start-dev --headless`. The time-skipping environment proves the workflow's rule in every run (workflows/lapse_test.go).
const envTestTemporal = "NOEMA_TEST_TEMPORAL_ADDRESS"

// REQ-AMB-006, REQ-EXE-006, INV-30, A1962: on a real Temporal server the timer the core starts expires the question, survives a worker that dies, and ends the investigation at 72 hours. The core's clock
// is SYNTHETIC and moves by hand, so the server's own time never decides a lapse: Postgres refuses each one until the core's clock reaches it.
func TestAMB05TheTimerRunsOnARealTemporalServerAndSurvivesAWorkerThatDies(t *testing.T) {
	addr := os.Getenv(envTestTemporal)
	if addr == "" {
		t.Skip("opt-in: " + envTestTemporal + " names no Temporal server")
	}
	c, err := client.Dial(client.Options{HostPort: addr})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	w := newResWorld(t)
	queueID, err := ids.New(clock.System{}, nil).ID("que")
	if err != nil {
		t.Fatal(err)
	}
	queue := "lapse-" + queueID // one queue for each run against the same server
	run := func() worker.Worker {
		wk := worker.New(c, queue, worker.Options{WorkerStopTimeout: time.Second})
		w.lapses.register(wk)
		if err := wk.Start(); err != nil {
			t.Fatal(err)
		}
		return wk
	}
	cfg := &WorkerConfig{Address: addr, TaskQueue: queue, ActivityTimeout: time.Second}
	w.lapses.Start(clzCtx(t), c, cfg, 5*time.Second)
	first := run()
	n := len(w.events())
	q := w.ask()
	until := func(what string, ok func() bool) {
		t.Helper()
		// 40 s, not 10: a workflow task that the dead worker had started is handed to the next worker only after the server's workflow task timeout (10 s by default), and the timer after it is 1 s (STM-04, A2164; CI run 52109064851).
		for range 800 {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s did not happen: state %s, events %s", what, w.state(), w.since(n))
	}
	time.Sleep(1500 * time.Millisecond) // the server's clock is far past every due time, and the core's is not
	if w.state() != "AWAITING_CLARIFICATION" || strings.Contains(w.since(n), "CLARIFICATION_EXPIRED") {
		t.Fatalf("a lapse was applied before its time: %s", w.since(n))
	}
	w.clk.Advance(10 * time.Minute)
	until("the expiry of the options", func() bool { return strings.Contains(w.since(n), "CLARIFICATION_EXPIRED") })
	first.Stop() // the worker dies while the timer sleeps
	w.clk.Advance(20 * time.Minute)
	second := run()
	defer second.Stop()
	until("dormancy", func() bool { return w.state() == "DORMANT" })
	w.clk.Advance(72 * time.Hour)
	until("the end", func() bool { return w.state() == "EXPIRED" })
	var res workflows.LapseResult
	if err := c.GetWorkflow(clzCtx(t), lapseWorkflowID(clzTenant, resInv, 3), "").Get(clzCtx(t), &res); err != nil || res.Status != workflows.LapseStatusExpired || strings.Join(res.Applied, " ") != "EXPIRE_OPTIONS GO_DORMANT EXPIRE" {
		t.Errorf("the timer ended %+v, %v", res, err)
	}
	if got := strings.Count(w.since(n), "CLARIFICATION_EXPIRED"); got != 1 {
		t.Errorf("%d expiries of question %s; want one", got, q.ClarificationId)
	}
}
