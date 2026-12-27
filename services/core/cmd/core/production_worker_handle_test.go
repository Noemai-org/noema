package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// A2194 (STM-04; REQ-EXE-006, REQ-OPS-003, INV-07, AGENT-08, AGENT-16): the drain, readiness and death tests of wire_worker_ports_test.go read the handle that buildWorker returns. These
// read the handle the core's own start returns (buildComposedWorker, the function main's composition calls), so the behaviour those tests prove is the behaviour production has.
// The ports are the real activities' port types; the Temporal connection is a recording stand-in. SYNTHETIC.

// startProduction starts the worker as the composition does, over activities with a blocking executor, and returns the handle with the activities the worker registered.
func startProduction(t *testing.T, drainMS string, conn Connection, log *[]string) (*workerHandle, *blockingExecutor, *workflows.EscalateActivities) {
	t.Helper()
	ex := &blockingExecutor{started: make(chan struct{}), release: make(chan struct{})}
	env := mcWorkerEnv()
	env[envWorkerShutdownDrain] = drainMS
	d := composeDeps{
		WorkerDial: func(context.Context, *WorkerConfig) (Connection, error) { return conn, nil },
		WorkerActivities: func() *workflows.EscalateActivities {
			return &workflows.EscalateActivities{Executor: ex, Reader: &probeReader{}, Issuer: &probeIssuer{}}
		},
	}
	h, err := buildComposedWorker(t.Context(), mcEnvOf(env), d)
	if err != nil || h == nil {
		t.Fatalf("handle %v, err %v", h, err)
	}
	cc, ok := conn.(*capConn)
	if !ok {
		return h, ex, nil
	}
	return h, ex, cc.w.acts.(*workflows.EscalateActivities)
}

func TestProductionStopDrainsInFlightActivitiesBeforeStoppingTheWorker(t *testing.T) {
	conn, log := newCap(nil)
	h, ex, acts := startProduction(t, "5000", conn, log)
	done := make(chan struct{})
	go func() { _, _ = acts.ExecuteGrant(context.Background(), "ten_a", "grt_1"); close(done) }()
	<-ex.started
	stopped := make(chan error, 1)
	go func() { stopped <- h.Stop() }()
	deadline := time.After(5 * time.Second)
	for {
		if ok, why := h.Check(); !ok {
			if !strings.Contains(why, "worker") {
				t.Fatalf("reason %q does not name the worker", why)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("readiness stayed true after Stop began")
		case <-time.After(time.Millisecond):
		}
	}
	select {
	case err := <-stopped:
		t.Fatalf("Stop returned (%v) while an activity was in flight", err)
	case <-time.After(20 * time.Millisecond):
	}
	if got := strings.Join(*log, ","); got != "start" {
		t.Fatalf("events %q: the production worker was stopped before the activity drained", got)
	}
	close(ex.release)
	if err := <-stopped; err != nil {
		t.Fatalf("Stop: %v, want nil after a full drain", err)
	}
	<-done
	if got := strings.Join(*log, ","); got != "start,stop,close" {
		t.Fatalf("events %q, want start,stop,close", got)
	}
}

func TestProductionStopGivesUpAfterTheDrainBoundAndRefusesNewActivities(t *testing.T) {
	conn, log := newCap(nil)
	h, ex, acts := startProduction(t, "30", conn, log)
	go func() { _, _ = acts.ExecuteGrant(context.Background(), "ten_a", "grt_1") }()
	<-ex.started
	if err := h.Stop(); !errors.Is(err, ErrWorkerDrainTimeout) {
		t.Fatalf("Stop: %v, want ErrWorkerDrainTimeout", err)
	}
	if got := strings.Join(*log, ","); got != "start,stop,close" {
		t.Fatalf("events %q, want start,stop,close once", got)
	}
	if _, err := acts.ExecuteGrant(context.Background(), "ten_a", "grt_2"); !errors.Is(err, ErrWorkerStopping) || ex.calls != 1 {
		t.Fatalf("err %v, port calls %d; want ErrWorkerStopping and no second call (AGENT-08)", err, ex.calls)
	}
	close(ex.release)
}

// The process readiness of a composed core reads the same handle: ready while the worker runs, not ready once Stop began.
func TestTheProcessIsNotReadyOnceItsWorkerHasStopped(t *testing.T) {
	conn, log := newCap(nil)
	h, _, _ := startProduction(t, "50", conn, log)
	if ok, reason := processReadiness(full(), okAPI, h)(); !ok || reason != "" {
		t.Fatalf("a running worker: ready %v, reason %q", ok, reason)
	}
	if err := h.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if ok, reason := processReadiness(full(), okAPI, h)(); ok || !strings.Contains(reason, "worker has stopped") {
		t.Fatalf("a stopped worker: ready %v, reason %q; want not ready, naming the worker", ok, reason)
	}
}

// REQ-OPS-003, A442: a worker that dies on its own turns the production handle not ready and its one fatal error still reaches the process (which exits non-zero).
func TestAProductionWorkerThatDiesIsNotReadyAndItsErrorReachesTheProcess(t *testing.T) {
	cc, log := newCap(nil)
	fc := &fatalConn{capConn: cc, fatal: make(chan error, 1)}
	h, _, _ := startProduction(t, "50", fc, log)
	fc.fatal <- errors.New("synthetic")
	select {
	case e := <-h.Fatal():
		if e == nil {
			t.Fatal("nil error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the fatal error did not reach the handle's channel")
	}
	if ok, why := h.Check(); ok || !strings.Contains(why, "worker has died") {
		t.Fatalf("ready %v, reason %q; want not ready, died", ok, why)
	}
}

// AGENT-16: with a worker configured, the drain bound is required with no default: absent, zero, negative or text is an error that names it, before a dial.
func TestProductionRefusesAWorkerWithoutADrainBound(t *testing.T) {
	for name, v := range map[string]string{"zero": "0", "negative": "-5", "text": "soon"} {
		conn, _ := newCap(nil)
		dials := 0
		env := mcWorkerEnv()
		env[envWorkerShutdownDrain] = v
		d := composeDeps{
			WorkerDial:       func(context.Context, *WorkerConfig) (Connection, error) { dials++; return conn, nil },
			WorkerActivities: func() *workflows.EscalateActivities { return &workflows.EscalateActivities{} },
		}
		h, err := buildComposedWorker(t.Context(), mcEnvOf(env), d)
		if h != nil || err == nil || !strings.Contains(err.Error(), envWorkerShutdownDrain) || strings.Contains(err.Error(), v+"\"") || dials != 0 {
			t.Errorf("%s: handle %v, err %v, dials %d", name, h, err, dials)
		}
	}
	env := mcWorkerEnv()
	delete(env, envWorkerShutdownDrain)
	if got := workerMissing(mcEnvOf(env)); len(got) != 1 || got[0] != envWorkerShutdownDrain {
		t.Errorf("missing %v; want the drain bound named as the gap", got)
	}
}
