package main

// EXE-19 (A1984, A1979; REQ-EXE-006, REQ-OPS-003; INV-07, INV-16, AGENT-13): how the process stops. A shutdown drain that ends by its time limit is logged once, through the process's
// redacting logger; one that finishes logs nothing. /readyz answers not ready from the moment shutdown begins, before the drain, and never goes back; /healthz does not change. A worker
// that dies on its own still ends the process with a non-zero code. Every value is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// A1984, REQ-EXE-006, AGENT-13: the drain passed its limit with an activity still running. One structured line says so, however often the process is closed. It names the setting
// and holds no address, tenant or grant. The worker is stopped all the same.
func TestADrainThatEndsByItsTimeLimitIsLoggedOnce(t *testing.T) {
	t.Parallel()
	p := &ptProbe{block: make(chan struct{}), started: make(chan string, 1)}
	clk := newSpClock()
	proc, conn, sink, log := spProcess(t, t.Context(), p, clk, spDial)
	release := sync.OnceFunc(func() { close(p.block) })
	t.Cleanup(release) // a test that fails early does not hold the close
	done := spHold(conn, p)
	closed := make(chan struct{})
	go func() { proc.Close(); close(closed) }()
	clk.awaitDrain(t)
	clk.Advance(spDrain - time.Millisecond)
	select {
	case <-closed:
		t.Error("the drain gave up before its limit")
	default:
	}
	if l := sink.drainLines(); len(l) != 0 {
		t.Errorf("logged %q before the limit", l)
	}
	clk.Advance(time.Millisecond)
	<-closed
	proc.Close()
	lines := sink.drainLines()
	release()
	<-done
	if len(lines) != 1 {
		t.Fatalf("drain lines %q; want exactly one", lines)
	}
	var got struct{ Level, Msg, Setting string }
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("the line is not structured: %v", err)
	}
	if got.Level != "WARN" || got.Setting != ptDrainSetting || !strings.Contains(got.Msg, "drain") || !strings.Contains(got.Msg, "limit") {
		t.Errorf("line %s; want a WARN that says the drain ended by its limit and names %s", lines[0], ptDrainSetting)
	}
	for _, s := range []string{spTenant, spGrant, "61234", "0123456789", "9876543210", fullEnv(t)[EnvTemporalAddress]} {
		if strings.Contains(lines[0], s) {
			t.Errorf("the line carries %q: %s", s, lines[0])
		}
	}
	if ev := strings.Join(*log, ","); !strings.HasSuffix(ev, "stop,close") || strings.Count(ev, "stop") != 1 {
		t.Errorf("events %q; want the worker stopped once", ev)
	}
}

// A1984, INV-07: a drain that ends because the work finished, or that had nothing to wait for, reports no error and logs nothing.
func TestADrainThatFinishesInTimeLogsNothing(t *testing.T) {
	t.Parallel()
	for _, busy := range []bool{true, false} {
		p := &ptProbe{block: make(chan struct{}), started: make(chan string, 1)}
		clk := newSpClock()
		proc, conn, sink, _ := spProcess(t, t.Context(), p, clk, spDial)
		release := sync.OnceFunc(func() { close(p.block) })
		t.Cleanup(release) // a test that fails early does not hold the close
		if busy {
			done := spHold(conn, p)
			closed := make(chan struct{})
			go func() { proc.Close(); close(closed) }()
			clk.awaitDrain(t)
			release()
			<-closed
			<-done
		}
		proc.Close()
		if err := proc.Worker.Stop(); err != nil {
			t.Errorf("busy %v: Stop reports %v after a full drain", busy, err)
		}
		if l := sink.drainLines(); len(l) != 0 {
			t.Errorf("busy %v: logged %q; want nothing", busy, l)
		}
	}
}

// REQ-OPS-003, INV-16: /readyz is not ready while the drain runs, before the worker is stopped, and stays so after the process has closed.
func TestReadyzRefusesWhileTheDrainRunsAndAfterIt(t *testing.T) {
	t.Parallel()
	p := &ptProbe{block: make(chan struct{}), started: make(chan string, 1)}
	clk := newSpClock()
	proc, conn, _, log := spProcess(t, t.Context(), p, clk, spDial)
	release := sync.OnceFunc(func() { close(p.block) })
	t.Cleanup(release) // a test that fails early does not hold the close
	spWantReady(t, proc)
	done := spHold(conn, p)
	closed := make(chan struct{})
	go func() { proc.Close(); close(closed) }()
	clk.awaitDrain(t)
	spWantStopping(t, proc, "during the drain")
	select {
	case <-closed:
		t.Error("the process closed with an activity in flight: this was not during the drain")
	default:
	}
	release()
	<-closed
	<-done
	if ev := strings.Join(*log, ","); !strings.HasSuffix(ev, "stop,close") {
		t.Errorf("events %q", ev)
	}
	spWantStopping(t, proc, "after the drain")
}

// REQ-OPS-003: the signal ends the process's context, and the very next /readyz refuses: nothing has to run first.
func TestReadyzRefusesFromTheSignalOn(t *testing.T) {
	t.Parallel()
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	proc, _, _, _ := spProcess(t, ctx, &ptProbe{}, newSpClock(), spDial)
	spWantReady(t, proc)
	signal()
	spWantStopping(t, proc, "after the signal")
	proc.Close()
	spWantStopping(t, proc, "after the close")
}

// REQ-OPS-003: a signal that arrives while the process starts (here, during the worker's dial) leaves a process that is never ready.
func TestAProcessStoppedDuringItsStartIsNeverReady(t *testing.T) {
	t.Parallel()
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	proc, _, sink, _ := spProcess(t, ctx, &ptProbe{}, newSpClock(), func(l *[]string, c *ptConn) (Connection, error) {
		signal()
		return c, nil
	})
	spWantStopping(t, proc, "stopped during the start")
	proc.Close()
	if l := sink.drainLines(); len(l) != 0 {
		t.Errorf("logged %q; want nothing", l)
	}
}

// A1984, A442, REQ-OPS-003: a worker that dies on its own still ends the process with code 1, and so does a listener that fails. No signal was sent, and /readyz refuses before the server
// is shut down.
func TestAFatalErrorStillExitsNonZeroAndReadyzRefusesBeforeTheServerStops(t *testing.T) {
	t.Parallel()
	for _, dies := range []string{"worker", "listener"} {
		ch := make(chan error, 1)
		proc, _, _, _ := spProcess(t, t.Context(), &ptProbe{}, newSpClock(), func(_ *[]string, c *ptConn) (Connection, error) { return spFatalConn{c, ch}, nil })
		spWantReady(t, proc)
		stopper, ok := any(proc).(interface{ stopFirst(httpServer) httpServer })
		if !ok {
			t.Fatal("nothing tells the process that its server is about to stop")
		}
		asked := false
		srv := spServer{newSfServer(), func() { asked = true; spWantStopping(t, proc, dies+" died") }}
		if dies == "worker" {
			ch <- errors.New("synthetic fatal error")
		} else {
			srv.listen = errors.New("synthetic: address in use")
		}
		if code := serve(t.Context(), stopper.stopFirst(srv), mergeFatal(t.Context(), proc.fatalChans()...), time.Minute, proc.Logger); code != 1 || !asked {
			t.Errorf("%s: code %d, server asked to stop %v; want 1 and true", dies, code, asked)
		}
	}
}

// REQ-OPS-003, INV-16 (run with -race): many readers, several closers and a signal at once. No reader sees ready again after it saw not ready, and the worker stops once.
func TestReadyzNeverComesBackUnderConcurrentStops(t *testing.T) {
	t.Parallel()
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	proc, _, _, log := spProcess(t, ctx, &ptProbe{}, newSpClock(), spDial)
	spWantReady(t, proc)
	var readers, closers sync.WaitGroup
	stop := make(chan struct{})
	for range 8 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for down := false; ; {
				code, body := spGet(proc, "/readyz")
				if down && code == http.StatusOK {
					t.Errorf("ready again after not ready: %s", body)
					return
				}
				down = down || code != http.StatusOK
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	for range 4 {
		closers.Add(1)
		go func() { defer closers.Done(); proc.Close() }()
	}
	signal()
	closers.Wait()
	spWantStopping(t, proc, "after every close returned")
	close(stop)
	readers.Wait()
	if ev := strings.Join(*log, ","); strings.Count(ev, "stop") != 1 {
		t.Errorf("events %q; want one stop", ev)
	}
}

// EXE-19's audit: buildWorker's TestEveryActivityPortIsBoundedByTheConfiguredTimeout also proved that a port's error reaches the caller. On the live path, for every port (AGENT-07: a
// failure is never read as success).
func TestEveryLiveActivityPassesItsPortsErrorOn(t *testing.T) {
	t.Parallel()
	b := activityBound{&activityGate{drain: spDrain}, time.Minute}
	want := errors.New("synthetic port failure")
	f := spFailing{want}
	ctx := t.Context()
	_, executor := boundedExecutor{f, b}.ExecuteGrant(ctx, spTenant, spGrant)
	_, reader := boundedReader{f, b}.ReadCaseByKey(ctx, spTenant, "idk_synthetic")
	_, issuer := boundedIssuer{f, b}.IssueRouteGrant(ctx, workflows.RouteGrantRequest{})
	_, evidence := boundedEvidence{f, b}.IssueEvidenceGrant(ctx, workflows.RouteGrantRequest{})
	_, verifier := boundedVerifier{f, b}.VerifyGrant(ctx, workflows.VerifyRequest{})
	_, ends := boundedEnds{f, b}.EndEscalation(ctx, workflows.EndRequest{})
	_, lapseReader := boundedLapseReader{f, b}.NextLapse(ctx, spTenant, "inv_synthetic")
	_, lapseApplier := boundedLapseApplier{f, b}.ApplyLapse(ctx, spTenant, "inv_synthetic", "EXPIRE")
	for port, err := range map[string]error{"executor": executor, "reader": reader, "issuer": issuer, "evidence": evidence, "verifier": verifier, "ends": ends, "lapse reader": lapseReader, "lapse applier": lapseApplier} {
		if !errors.Is(err, want) {
			t.Errorf("%s: error %v; want the port's own", port, err)
		}
	}
}

// INV-16: a check that was already running when the stop began does not report ready, whether the stop is the process's or the signal's. A process that is not stopping gives the inner
// answer unchanged, and one that is does not ask the inner check at all (its pools may be closed).
func TestACheckInFlightWhenTheStopBeginsDoesNotReportReady(t *testing.T) {
	t.Parallel()
	for _, by := range []string{"close", "signal"} {
		ctx, signal := context.WithCancel(t.Context())
		defer signal()
		var s stopState
		begin := map[string]func(){"close": s.begin, "signal": signal}[by]
		asked := 0
		check := s.readiness(ctx, func() (bool, string) { asked++; begin(); return true, "" })
		for range 2 {
			if ok, reason := check(); ok || reason != reasonStopping {
				t.Errorf("%s: ready %v, reason %q; want not ready, stopping", by, ok, reason)
			}
		}
		if asked != 1 {
			t.Errorf("%s: the inner check was asked %d times; want once, before the stop", by, asked)
		}
	}
	var s stopState
	if ok, reason := s.readiness(t.Context(), func() (bool, string) { return false, "synthetic" })(); ok || reason != "synthetic" {
		t.Errorf("not stopping: ready %v, reason %q; want the inner answer", ok, reason)
	}
}

// REQ-OPS-003: the server main runs is the one that begins the stop: shut down with no signal and no close, /readyz refuses.
func TestTheProcessesOwnServerBeginsTheStop(t *testing.T) {
	t.Parallel()
	proc, _, _, _ := spProcess(t, t.Context(), &ptProbe{}, newSpClock(), spDial)
	spWantReady(t, proc)
	if err := proc.server("127.0.0.1:0").Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	spWantStopping(t, proc, "after the server was told to stop")
}
