package main

// EXE-19 (A1893, interim; the Founder's order of 24 Dec 2026, "Build protections first"): the protections that only buildWorker proved (removed in EXE-19's second PR), now proved on the live path,
// buildComposedWorkerWith and RunningWorker.Stop. Every activity the live worker registers (the escalation's and what the composition adds, AMB-05's lapse timer) is bounded by the
// activity timeout (REQ-EXE-005, AGENT-16), drained by Stop within NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS (REQ-EXE-006, INV-07) and refused once Stop began (AGENT-08, INV-07). The drain
// setting follows the other worker settings: missing is a named gap (A486), present and invalid is fatal and named without its value (A469). A missing port, or an activities value
// the gate does not know, is refused before a dial. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const ptDrainSetting = "NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS"

type ptCall struct {
	port     string
	deadline time.Time
	has      bool
}

// ptProbe is every port of every activity the live worker registers. It records each call with its deadline; with block set, a call waits until it is closed.
type ptProbe struct {
	mu      sync.Mutex
	calls   []ptCall
	block   chan struct{}
	started chan string
}

func (p *ptProbe) seen(ctx context.Context, port string) {
	d, ok := ctx.Deadline()
	p.mu.Lock()
	p.calls = append(p.calls, ptCall{port, d, ok})
	p.mu.Unlock()
	if p.started != nil {
		p.started <- port
	}
	if p.block != nil {
		<-p.block
	}
}

func (p *ptProbe) got() []ptCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]ptCall(nil), p.calls...)
}

func (p *ptProbe) ExecuteGrant(ctx context.Context, _, g string) (workflows.GrantRun, error) {
	p.seen(ctx, "executor")
	return workflows.GrantRun{GrantID: g}, nil
}
func (p *ptProbe) ReadCaseByKey(ctx context.Context, _, _ string) (workflows.CaseView, error) {
	p.seen(ctx, "reader")
	return workflows.CaseView{}, nil
}
func (p *ptProbe) IssueRouteGrant(ctx context.Context, _ workflows.RouteGrantRequest) (string, error) {
	p.seen(ctx, "issuer")
	return "grt_synthetic", nil
}
func (p *ptProbe) IssueEvidenceGrant(ctx context.Context, _ workflows.RouteGrantRequest) (string, error) {
	p.seen(ctx, "evidence")
	return "grt_synthetic", nil
}
func (p *ptProbe) VerifyGrant(ctx context.Context, _ workflows.VerifyRequest) (string, error) {
	p.seen(ctx, "verifier")
	return "", nil
}
func (p *ptProbe) EndEscalation(ctx context.Context, _ workflows.EndRequest) (bool, error) {
	p.seen(ctx, "ends")
	return false, nil
}
func (p *ptProbe) NextLapse(ctx context.Context, _, _ string) (workflows.LapseDue, error) {
	p.seen(ctx, "lapse reader")
	return workflows.LapseDue{}, nil
}
func (p *ptProbe) ApplyLapse(ctx context.Context, _, _, _ string) (workflows.LapseApplied, error) {
	p.seen(ctx, "lapse applier")
	return workflows.LapseApplied{}, nil
}

// ptAllPorts are the ports one full call of every registered activity reaches.
var ptAllPorts = []string{"executor", "reader", "issuer", "evidence", "verifier", "ends", "lapse reader", "lapse applier"}

func ptActs(p *ptProbe) *workflows.EscalateActivities {
	return &workflows.EscalateActivities{Executor: p, Reader: p, Issuer: p, Evidence: p, Verifier: p, Ends: p}
}

// ptLapses registers what AMB-05 adds to the worker: the lapse workflow and its activities over p.
func ptLapses(p *ptProbe) func(registry) {
	return func(r registry) {
		r.RegisterWorkflowWithOptions(workflows.ClarificationLapse, workflow.RegisterOptions{Name: workflows.LapseWorkflowName})
		r.RegisterActivity(&workflows.LapseActivities{Reader: p, Applier: p})
	}
}

// ptWorker keeps every activities value that was registered, in order.
type ptWorker struct {
	log  *[]string
	acts []any
}

func (w *ptWorker) RegisterWorkflowWithOptions(any, workflow.RegisterOptions) {}
func (w *ptWorker) RegisterActivity(a any)                                    { w.acts = append(w.acts, a) }
func (w *ptWorker) Start() error                                              { *w.log = append(*w.log, "start"); return nil }
func (w *ptWorker) Stop()                                                     { *w.log = append(*w.log, "stop") }

type ptConn struct {
	log *[]string
	w   *ptWorker
}

func (c *ptConn) NewWorker(string) temporalWorker { return c.w }
func (c *ptConn) Close()                          { *c.log = append(*c.log, "close") }

func ptDeps(log *[]string, conn *ptConn, acts *workflows.EscalateActivities) composeDeps {
	return composeDeps{
		WorkerDial: func(context.Context, *WorkerConfig) (Connection, error) {
			*log = append(*log, "dial")
			return conn, nil
		},
		WorkerActivities: func() *workflows.EscalateActivities { return acts },
	}
}

func ptEnv(drain string) envMap {
	e := mcWorkerEnv()
	e[ptDrainSetting] = drain
	return e
}

// ptStart starts the live worker over p, with the escalation's activities from the seam and the lapse timer's from the composition.
func ptStart(t *testing.T, env envMap, p *ptProbe) (*RunningWorker, *ptConn, *[]string) {
	t.Helper()
	log := &[]string{}
	conn := &ptConn{log: log, w: &ptWorker{log: log}}
	rw, err := buildComposedWorkerWith(t.Context(), mcEnvOf(env), ptDeps(log, conn, ptActs(p)), nil, ptLapses(p))
	if err != nil || rw == nil {
		t.Fatalf("worker %v, error %v; want a started worker", rw, err)
	}
	return rw, conn, log
}

// ptCallAll calls every activity the worker registered, once, with a context that has no deadline of its own, and returns each activity's error.
func ptCallAll(t *testing.T, conn *ptConn) map[string]error {
	t.Helper()
	bg := context.Background()
	out := map[string]error{}
	for _, a := range conn.w.acts {
		switch v := a.(type) {
		case *workflows.EscalateActivities:
			_, out["ExecuteGrant"] = v.ExecuteGrant(bg, "ten_synthetic", "grt_synthetic")
			_, out["ReadBackCase"] = v.ReadBackCase(bg, "ten_synthetic", "idk_synthetic")
			_, out["IssueRouteGrant"] = v.IssueRouteGrant(bg, workflows.RouteGrantRequest{TenantID: "ten_synthetic"})
			_, out["IssueEvidenceGrant"] = v.IssueEvidenceGrant(bg, workflows.RouteGrantRequest{TenantID: "ten_synthetic"})
			_, out["VerifyRead"] = v.VerifyRead(bg, workflows.VerifyRequest{TenantID: "ten_synthetic"})
			_, out["EndEscalation"] = v.EndEscalation(bg, workflows.EndRequest{TenantID: "ten_synthetic"})
		case *workflows.LapseActivities:
			_, out["ReadLapseDue"] = v.ReadLapseDue(bg, "ten_synthetic", "inv_synthetic")
			_, out["ApplyLapse"] = v.ApplyLapse(bg, "ten_synthetic", "inv_synthetic", "EXPIRE")
		default:
			t.Fatalf("the worker registered %T, which this test does not know", a)
		}
	}
	if len(out) != 8 {
		t.Fatalf("activities called %v; want the escalation's six and the lapse timer's two", out)
	}
	return out
}

// item 1. REQ-EXE-005, AGENT-16: every activity port call on the live path carries a deadline of NOEMA_TEMPORAL_ACTIVITY_TIMEOUT_MS (30 s here), the lapse timer's included, and
// reaches its port once.
func TestEveryLiveActivityPortCallIsBoundedByTheActivityTimeout(t *testing.T) {
	p := &ptProbe{}
	rw, conn, _ := ptStart(t, ptEnv("5000"), p)
	defer rw.Stop()
	start := clock.System{}.Now()
	ptCallAll(t, conn)
	calls := p.got()
	byPort := map[string][]ptCall{}
	for _, c := range calls {
		byPort[c.port] = append(byPort[c.port], c)
	}
	for _, port := range ptAllPorts {
		seen := byPort[port]
		if len(seen) != 1 || !seen[0].has {
			t.Errorf("%s: calls %+v; want exactly one, with a deadline", port, seen)
			continue
		}
		if left := seen[0].deadline.Sub(start); left <= 0 || left > 31*time.Second {
			t.Errorf("%s: deadline in %v; want within the configured 30 s", port, left)
		}
	}
}

// item 2. REQ-EXE-006, INV-07: Stop on the live path lets an in-flight activity finish before it stops the worker and closes the connection.
func TestLiveStopDrainsAnInFlightActivityBeforeStoppingTheWorker(t *testing.T) {
	p := &ptProbe{block: make(chan struct{}), started: make(chan string, 1)}
	released := false
	defer func() {
		if !released {
			close(p.block)
		}
	}()
	rw, conn, log := ptStart(t, ptEnv("5000"), p)
	acts := conn.w.acts[0].(*workflows.EscalateActivities)
	done := make(chan struct{})
	go func() { _, _ = acts.ExecuteGrant(context.Background(), "ten_synthetic", "grt_synthetic"); close(done) }()
	<-p.started
	stopped := make(chan struct{})
	go func() { rw.Stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("Stop returned while an activity was in flight: no drain")
	case <-time.After(20 * time.Millisecond):
	}
	if got := strings.Join(*log, ","); got != "dial,start" {
		t.Fatalf("events %q: the worker was stopped before the activity drained", got)
	}
	close(p.block)
	released = true
	<-stopped
	<-done
	if got := strings.Join(*log, ","); got != "dial,start,stop,close" {
		t.Fatalf("events %q; want dial,start,stop,close", got)
	}
}

// ptStopper is the Stop that reports: a Stop that reports nothing cannot say that the drain bound passed with an activity still running (AGENT-16).
func ptStopper(t *testing.T, rw *RunningWorker) interface{ Stop() error } {
	t.Helper()
	s, ok := any(rw).(interface{ Stop() error })
	if !ok {
		t.Fatal("RunningWorker.Stop reports nothing: a drain that passed its bound is not reported (AGENT-16)")
	}
	return s
}

// item 2. AGENT-16, REQ-EXE-006: an activity that does not finish within NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS (30 ms here) does not hold the process: Stop reports ErrWorkerDrainTimeout
// and still stops the worker and closes the connection, once.
func TestLiveStopGivesUpAfterTheDrainBound(t *testing.T) {
	p := &ptProbe{block: make(chan struct{}), started: make(chan string, 1)}
	defer close(p.block)
	rw, conn, log := ptStart(t, ptEnv("30"), p)
	s := ptStopper(t, rw)
	acts := conn.w.acts[0].(*workflows.EscalateActivities)
	go func() { _, _ = acts.ExecuteGrant(context.Background(), "ten_synthetic", "grt_synthetic") }()
	<-p.started
	returned := make(chan error, 1)
	go func() { returned <- s.Stop() }()
	select {
	case err := <-returned:
		if !errors.Is(err, ErrWorkerDrainTimeout) {
			t.Fatalf("Stop: %v; want ErrWorkerDrainTimeout", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not give up after the drain bound")
	}
	if err := s.Stop(); err != nil && !errors.Is(err, ErrWorkerDrainTimeout) {
		t.Fatalf("second Stop: %v", err)
	}
	if got := strings.Join(*log, ","); got != "dial,start,stop,close" {
		t.Fatalf("events %q; want dial,start,stop,close once", got)
	}
}

// item 3. AGENT-08, INV-07: once Stop began, no activity of the live worker reaches its port, the lapse timer's included: each fails with ErrWorkerStopping.
func TestNoLiveActivityReachesItsPortAfterStop(t *testing.T) {
	p := &ptProbe{}
	rw, conn, _ := ptStart(t, ptEnv("5000"), p)
	rw.Stop()
	for name, err := range ptCallAll(t, conn) {
		if !errors.Is(err, ErrWorkerStopping) {
			t.Errorf("%s after Stop: error %v; want ErrWorkerStopping", name, err)
		}
	}
	if calls := p.got(); len(calls) != 0 {
		t.Errorf("ports reached after Stop: %+v; want none", calls)
	}
}

// item 4. A486, AGENT-16: NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS is a worker setting with no default. Missing from a configured worker, it is a gap like the others: no worker, no error,
// no dial, and /readyz names it, never a value. Alone, it asks for a worker that is incomplete.
func TestAMissingDrainBoundIsAGapNamedByReadyz(t *testing.T) {
	p := &ptProbe{}
	log := &[]string{}
	conn := &ptConn{log: log, w: &ptWorker{log: log}}
	noDrain := mcWorkerEnv()
	delete(noDrain, ptDrainSetting)
	rw, err := buildComposedWorkerWith(t.Context(), mcEnvOf(noDrain), ptDeps(log, conn, ptActs(p)), nil, ptLapses(p))
	if rw != nil {
		rw.Stop()
	}
	if rw != nil || err != nil || len(*log) != 0 {
		t.Fatalf("no drain bound: worker %v, error %v, events %v; want no worker, no error, no dial", rw, err, *log)
	}
	var sink strings.Builder
	proc, err := mcProcess(t, noDrain, ptDeps(log, conn, ptActs(p)), &sink)
	if err != nil || proc == nil || proc.Handler == nil || proc.Worker != nil {
		t.Fatalf("process %v, error %v; want a process with no worker", proc, err)
	}
	code, body := mcReadyz(proc)
	proc.Close()
	if want := "worker: " + ptDrainSetting + " missing"; code != http.StatusServiceUnavailable || !strings.Contains(body, want) {
		t.Errorf("status %d, body %s; want 503 naming %q", code, body, want)
	}
	if m := workerMissing(mcEnvOf(envMap{ptDrainSetting: "5000"})); len(m) == 0 {
		t.Error("the drain bound alone names no missing worker setting; want an incomplete worker")
	}
}

// item 4. A469, AGENT-16: a drain bound that is present and not a positive whole number of milliseconds is fatal, also with the other settings missing, and the error names the
// setting and never the value. Nothing is dialled.
func TestAnInvalidDrainBoundIsFatalAndNamedWithoutItsValue(t *testing.T) {
	for _, bad := range []string{"0", "-5", "soon-synthetic", "1.5", "99999999999999999999"} {
		for name, e := range map[string]envMap{"complete": ptEnv(bad), "address only": {EnvTemporalAddress: "temporal.synthetic:7233", ptDrainSetting: bad}} {
			p := &ptProbe{}
			log := &[]string{}
			conn := &ptConn{log: log, w: &ptWorker{log: log}}
			rw, err := buildComposedWorkerWith(t.Context(), mcEnvOf(e), ptDeps(log, conn, ptActs(p)), nil, ptLapses(p))
			if rw != nil {
				rw.Stop()
			}
			if rw != nil || err == nil || !strings.Contains(err.Error(), ptDrainSetting) || strings.Contains(err.Error(), bad) || len(*log) != 0 {
				t.Errorf("%s, drain %q: worker %v, error %v, events %v; want an error naming %s without the value, and no dial", name, bad, rw, err, *log, ptDrainSetting)
			}
		}
	}
}

// item 5. AGENT-16, INV-30: a live worker whose escalation activities lack the executor, the reader or the issuer is refused before a dial, whether the activities come from the seam
// or from the composition (built); the error names the port. A half worker is never started.
func TestALiveWorkerMissingAPortIsRefusedBeforeADial(t *testing.T) {
	cases := map[string]func(*workflows.EscalateActivities){
		"executor": func(a *workflows.EscalateActivities) { a.Executor = nil },
		"reader":   func(a *workflows.EscalateActivities) { a.Reader = nil },
		"issuer":   func(a *workflows.EscalateActivities) { a.Issuer = nil },
	}
	for port, drop := range cases {
		for _, source := range []string{"seam", "built"} {
			p := &ptProbe{}
			acts := ptActs(p)
			drop(acts)
			log := &[]string{}
			conn := &ptConn{log: log, w: &ptWorker{log: log}}
			d, built := ptDeps(log, conn, acts), (*workflows.EscalateActivities)(nil)
			if source == "built" {
				d.WorkerActivities, built = nil, acts
			}
			rw, err := buildComposedWorkerWith(t.Context(), mcEnvOf(ptEnv("5000")), d, built, ptLapses(p))
			if rw != nil {
				rw.Stop()
			}
			if rw != nil || err == nil || !strings.Contains(err.Error(), port) || len(*log) != 0 {
				t.Errorf("%s, no %s: worker %v, error %v, events %v; want an error naming the %s and no dial", source, port, rw, err, *log, port)
			}
		}
	}
}

// ptStranger is an activities value whose ports the gate does not know.
type ptStranger struct{}

func (ptStranger) Act(context.Context) error { return nil }

// item 1 to 3. REQ-EXE-005, AGENT-16: an activities value the composition adds and the gate cannot bound would run with no deadline, no drain and no refusal after Stop; it is refused
// before a dial, and the error names no value.
func TestAnActivityTheGateDoesNotKnowIsRefusedBeforeADial(t *testing.T) {
	p := &ptProbe{}
	log := &[]string{}
	conn := &ptConn{log: log, w: &ptWorker{log: log}}
	stranger := func(r registry) { r.RegisterActivity(&ptStranger{}) }
	rw, err := buildComposedWorkerWith(t.Context(), mcEnvOf(ptEnv("5000")), ptDeps(log, conn, ptActs(p)), nil, ptLapses(p), stranger)
	if rw != nil {
		rw.Stop()
	}
	if rw != nil || err == nil || len(*log) != 0 {
		t.Fatalf("worker %v, error %v, events %v; want a refusal and no dial", rw, err, *log)
	}
	if strings.Contains(err.Error(), "temporal.synthetic") {
		t.Errorf("the error carries the address: %v", err)
	}
}
