package main

// The helpers of stopping_test.go (EXE-19): the whole core composed over a simulated clock, a worker whose activity can be held, and what the process says of itself. SYNTHETIC throughout.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const spTenant, spGrant = "ten_synthetic_0123456789", "grt_synthetic_9876543210"

// spDrain is the drain bound of every process here. It is a number no other part of the core waits for, so spClock knows the drain by it.
const spDrain = 61234 * time.Millisecond

// spClock is the process's simulated clock. It says, on draining, that a drain has begun to wait for its limit; the limit passes only when a test advances the clock.
type spClock struct {
	*clock.Manual
	draining chan struct{}
}

func newSpClock() spClock {
	return spClock{clock.NewManual(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)), make(chan struct{}, 1)}
}

func (c spClock) After(d time.Duration) <-chan time.Time {
	ch := c.Manual.After(d)
	if d == spDrain {
		c.draining <- struct{}{}
	}
	return ch
}

// awaitDrain returns once the drain waits on the clock. The real time here only ends a test that would otherwise hang.
func (c spClock) awaitDrain(t *testing.T) {
	t.Helper()
	select {
	case <-c.draining:
	case <-time.After(10 * time.Second):
		t.Fatal("the drain never waited on the process's clock (AGENTS section 7: time only through the clock interface)")
	}
}

// spSink is the process's log output, safe to read while the process writes to it.
type spSink struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *spSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// drainLines are the log lines that speak of the drain.
func (s *spSink) drainLines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, l := range strings.Split(s.b.String(), "\n") {
		if strings.Contains(l, "drain") {
			out = append(out, l)
		}
	}
	return out
}

// spProcess composes the whole core as TestTheWholeCoreComposes... does, so that /readyz is 200 before shutdown, with p's ports behind the worker's activities and clk as its clock.
func spProcess(t *testing.T, ctx context.Context, p *ptProbe, clk spClock, dial func(*[]string, *ptConn) (Connection, error)) (*Process, *ptConn, *spSink, *[]string) {
	t.Helper()
	e := fullEnv(t)
	e[ptDrainSetting] = strconv.FormatInt(spDrain.Milliseconds(), 10)
	log, sink := &[]string{}, &spSink{}
	conn := &ptConn{log: log, w: &ptWorker{log: log}}
	d := productionDeps()
	d.StandingStart = noStandingStart
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) {
		w, err := wire(in)
		if err == nil {
			w.PackSets = map[string]packset.Set{fullTenant: realSetBoundTo(t, "en-NG")}
		}
		return w, err
	}
	d.Surfaces.Recovery = &sfReader{}
	d.WorkerActivities = func() *workflows.EscalateActivities { return ptActs(p) }
	d.WorkerDial = func(context.Context, *WorkerConfig) (Connection, error) { return dial(log, conn) }
	proc, err := newProcess(ctx, mcEnvOf(e), clk, ids.New(clk, nil), sink, d)
	if err != nil {
		t.Fatalf("the process does not compose: %v", err)
	}
	t.Cleanup(proc.Close)
	<-proc.Surfaces.Recovery.Done()
	return proc, conn, sink, log
}

func spDial(_ *[]string, c *ptConn) (Connection, error) { return c, nil }

func spGet(p *Process, path string) (int, string) {
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func spWantReady(t *testing.T, p *Process) {
	t.Helper()
	if code, body := spGet(p, "/readyz"); code != http.StatusOK {
		t.Fatalf("before shutdown /readyz is %d %s; want 200, or the test proves nothing", code, body)
	}
}

// spWantStopping: /readyz has the status and the shape of any other refusal and says only that the process is stopping; /healthz is what it always is.
func spWantStopping(t *testing.T, p *Process, when string) {
	t.Helper()
	if code, body := spGet(p, "/readyz"); code != http.StatusServiceUnavailable || body != `{"status":"not_ready","reason":"stopping"}` {
		t.Errorf("%s: /readyz is %d %s; want 503 not_ready, reason stopping", when, code, body)
	}
	if code, body := spGet(p, "/healthz"); code != http.StatusOK || body != `{"status":"ok"}` {
		t.Errorf("%s: /healthz is %d %s; want 200 ok, unchanged", when, code, body)
	}
}

// spHold puts one activity in flight on the worker and returns when it is inside its port; done is closed when it has returned.
func spHold(conn *ptConn, p *ptProbe) (done chan struct{}) {
	acts := conn.w.acts[0].(*workflows.EscalateActivities)
	done = make(chan struct{})
	go func() { _, _ = acts.ExecuteGrant(context.Background(), spTenant, spGrant); close(done) }()
	<-p.started
	return done
}

// spServer asks a question at the moment the server is told to shut down.
type spServer struct {
	*sfServer
	at func()
}

func (s spServer) Shutdown(ctx context.Context) error { s.at(); return s.sfServer.Shutdown(ctx) }

type spFatalConn struct {
	*ptConn
	ch chan error
}

func (c spFatalConn) Fatal() <-chan error { return c.ch }
func (c spFatalConn) Ready() bool         { return true }

// spFailing is every port, and each call fails with err.
type spFailing struct{ err error }

func (f spFailing) ExecuteGrant(context.Context, string, string) (workflows.GrantRun, error) {
	return workflows.GrantRun{}, f.err
}
func (f spFailing) ReadCaseByKey(context.Context, string, string) (workflows.CaseView, error) {
	return workflows.CaseView{}, f.err
}
func (f spFailing) IssueRouteGrant(context.Context, workflows.RouteGrantRequest) (string, error) {
	return "", f.err
}
func (f spFailing) IssueEvidenceGrant(context.Context, workflows.RouteGrantRequest) (string, error) {
	return "", f.err
}
func (f spFailing) VerifyGrant(context.Context, workflows.VerifyRequest) (string, error) {
	return "", f.err
}
func (f spFailing) EndEscalation(context.Context, workflows.EndRequest) (bool, error) {
	return false, f.err
}
func (f spFailing) NextLapse(context.Context, string, string) (workflows.LapseDue, error) {
	return workflows.LapseDue{}, f.err
}
func (f spFailing) ApplyLapse(context.Context, string, string, string) (workflows.LapseApplied, error) {
	return workflows.LapseApplied{}, f.err
}
