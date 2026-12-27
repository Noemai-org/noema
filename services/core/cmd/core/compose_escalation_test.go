package main

// A1255 (items 1 and 2; REQ-TRU-010, REQ-EXE-006, REQ-RCV-002; INV-03, INV-12, AGENT-08; A503): the queue is the pack's routing entry for the phase of the clocks, never a constant; the
// start asks Trust for the create grant before it starts the workflow and starts nothing when Trust does not allow; a second start of the same disposition finds the first. Every value is
// SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.temporal.io/api/serviceerror"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/priorityrouting"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const routingMember = `{"table_id":"syn.priority_routing","version":1,"label":"SYNTHETIC","phases":{
"NOT_STARTED":{"priority":"LOW","owner_queue":"QUEUE_IDLE"},"RUNNING":{"priority":"NORMAL","owner_queue":"QUEUE_RUN"},
"AT_RISK":{"priority":"HIGH","owner_queue":"QUEUE_RISK"},"BREACHED":{"priority":"HIGH","owner_queue":"QUEUE_LATE"}}}`

type scopeSpy struct {
	sc  trustport.RouteScope
	err error
	got []string
}

func (s *scopeSpy) ScopeFor(_ context.Context, tenantID, corr string, _ intake.Session) (trustport.RouteScope, error) {
	s.got = append(s.got, tenantID+"/"+corr)
	return s.sc, s.err
}

type clocksStub struct {
	set intake.ClockSet
	err error
	q   intake.ClockQuery
}

func (c *clocksStub) Applicable(_ context.Context, q intake.ClockQuery) (intake.ClockSet, error) {
	c.q = q
	return c.set, c.err
}
func (c *clocksStub) Route(context.Context, intake.ClockQuery, []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{}, nil
}

var synNow = time.Date(2026, 10, 1, 8, 40, 0, 0, time.UTC)

func queues(t *testing.T, set intake.ClockSet) (escalationQueues, *clocksStub, *scopeSpy) {
	t.Helper()
	table, err := priorityrouting.Parse([]byte(routingMember))
	if err != nil {
		t.Fatal(err)
	}
	cs := &clocksStub{set: set}
	sp := &scopeSpy{sc: trustport.RouteScope{IntentNode: "node_a", EvidenceSnapshotID: "evs_1"}}
	return escalationQueues{scopes: sp, clocks: cs, clock: clock.NewManual(synNow), table: table}, cs, sp
}

func oneClock(anchor *int64) intake.ClockSet {
	return intake.ClockSet{AtRisk: clocks.Ratio{Num: 1, Den: 4}, Clocks: []intake.ClockInstance{{Clock: contracts.ClockV1{ClockId: "syn.clock.t", AnchorEvent: "e", DurationSeconds: 3600, Label: contracts.ClockV1LabelSYNTHETIC}, Anchor: anchor}}}
}

func escCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return telemetry.WithCorrelation(ctx, "corr_abc123")
}

func TestTheQueueIsThePacksEntryForThePhaseTheClocksGive(t *testing.T) {
	s := orchestrator.Session{TenantID: "ten_a", PrincipalID: "prn_1", Role: "role_a"}
	at := func(sec int64) *int64 { v := synNow.Unix() - sec; return &v }
	for name, c := range map[string]struct {
		anchor *int64
		want   string
	}{"no anchor is not started": {nil, "QUEUE_IDLE"}, "running": {at(60), "QUEUE_RUN"}, "at risk": {at(3000), "QUEUE_RISK"}, "breached": {at(7200), "QUEUE_LATE"}} {
		q, cs, sp := queues(t, oneClock(c.anchor))
		got, err := q.QueueFor(escCtx(t), s, "dec_1")
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
		if cs.q.IntentNode != "node_a" || cs.q.SnapshotID != "evs_1" || cs.q.TenantID != "ten_a" || len(sp.got) != 1 || sp.got[0] != "ten_a/corr_abc123" {
			t.Errorf("%s: the clocks were asked %+v and the scope by %v", name, cs.q, sp.got)
		}
	}
}

func TestTheMostSevereClockDecidesTheQueueAndNothingIsGuessed(t *testing.T) {
	s := orchestrator.Session{TenantID: "ten_a", PrincipalID: "prn_1", Role: "role_a"}
	old := synNow.Unix() - 7200
	set := oneClock(&old)
	set.Clocks = append(set.Clocks, intake.ClockInstance{Clock: set.Clocks[0].Clock})
	q, _, _ := queues(t, set)
	if got, err := q.QueueFor(escCtx(t), s, "dec_1"); err != nil || got != "QUEUE_LATE" {
		t.Errorf("%q, %v; want the breached clock's queue", got, err)
	}
	// No clock applies, a failing read, a scope that fails: an error and no queue.
	q, _, _ = queues(t, intake.ClockSet{AtRisk: clocks.Ratio{Num: 1, Den: 4}})
	if got, err := q.QueueFor(escCtx(t), s, "dec_1"); !errors.Is(err, ErrEscalationQueue) || got != "" {
		t.Errorf("no clock: %q, %v", got, err)
	}
	q, cs, _ := queues(t, oneClock(nil))
	cs.err = errors.New("read failed")
	if got, err := q.QueueFor(escCtx(t), s, "dec_1"); !errors.Is(err, ErrEscalationQueue) || got != "" {
		t.Errorf("clock read: %q, %v", got, err)
	}
	q, _, sp := queues(t, oneClock(nil))
	sp.err = trustport.ErrNoRouteScope
	if got, err := q.QueueFor(escCtx(t), s, "dec_1"); !errors.Is(err, ErrEscalationQueue) || got != "" {
		t.Errorf("scope: %q, %v", got, err)
	}
}

type stepStub struct {
	res  trustport.RouteResult
	err  error
	reqs []trustport.StepRequest
}

func (s *stepStub) DecideStep(_ context.Context, r trustport.StepRequest) (trustport.RouteResult, error) {
	s.reqs = append(s.reqs, r)
	return s.res, s.err
}

type starterStub struct {
	got []EscalationStart
	err error
}

func (s *starterStub) Start(_ context.Context, r EscalationStart) (StartedEscalation, error) {
	s.got = append(s.got, r)
	return StartedEscalation{WorkflowID: "wf", RunID: "run"}, s.err
}

func startReq() orchestrator.EscalationRequest {
	return orchestrator.EscalationRequest{InvestigationID: "inv_1", DispositionDecisionID: "dec_disp", IntentRef: "int_1@1", Queue: "QUEUE_IDLE"}
}

var startSession = orchestrator.Session{TenantID: "ten_a", PrincipalID: "prn_1", Role: "role_a"}

func allow() trustport.RouteResult {
	return trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_create", GrantIDs: []string{"grt_create"}}
}

func TestTheStartAsksTrustForTheCreateGrantThenStartsTheWorkflowWithIt(t *testing.T) {
	tr, st := &stepStub{res: allow()}, &starterStub{}
	if err := (escalationStart{create: tstCreate, trust: tr, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, startReq()); err != nil {
		t.Fatal(err)
	}
	r := tr.reqs[0]
	if r.CapabilityID != tstCreate || r.DispositionDecisionID != "dec_disp" || r.CorrelationID != "corr_abc123" || r.TenantID != "ten_a" || r.CaseID != "" {
		t.Errorf("Trust was asked %+v", r)
	}
	g := st.got[0]
	if g.CreateGrantID != "grt_create" || g.DispositionDecisionID != "dec_disp" || g.PlannedQueue != "QUEUE_IDLE" || g.CorrelationID != "corr_abc123" || g.Session != startSession {
		t.Errorf("the workflow was started with %+v", g)
	}
}

func TestNothingIsStartedWhenTrustDoesNotAllowTheCreate(t *testing.T) {
	for name, tr := range map[string]*stepStub{
		"deny":      {res: trustport.RouteResult{Outcome: "DENY"}},
		"error":     {err: errors.New("trust down")},
		"no grant":  {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_create"}},
		"bad grant": {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_create", GrantIDs: []string{"x"}}},
	} {
		st := &starterStub{}
		if err := (escalationStart{create: tstCreate, trust: tr, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, startReq()); err == nil || len(st.got) != 0 {
			t.Errorf("%s: err %v, started %d", name, err, len(st.got))
		}
	}
}

func TestASecondStartOfTheSameDispositionIsNotAnError(t *testing.T) {
	st := &starterStub{err: &serviceerror.WorkflowExecutionAlreadyStarted{}}
	if err := (escalationStart{create: tstCreate, trust: &stepStub{res: allow()}, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, startReq()); err != nil {
		t.Fatalf("err %v", err)
	}
	st.err = errors.New("temporal down")
	if err := (escalationStart{create: tstCreate, trust: &stepStub{res: allow()}, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, startReq()); err == nil {
		t.Fatal("a failed start was taken for a started one")
	}
}

func TestTheLateEscalationRefusesUntilItsPartsAreBuilt(t *testing.T) {
	l := &lateEscalation{}
	if err := l.Start(escCtx(t), startSession, startReq()); !errors.Is(err, ErrEscalationNotReady) {
		t.Fatalf("err %v", err)
	}
	st := &starterStub{}
	l.set(escalationStart{create: tstCreate, trust: &stepStub{res: allow()}, starter: st, timeout: time.Minute})
	if err := l.Start(escCtx(t), startSession, startReq()); err != nil || len(st.got) != 1 {
		t.Fatalf("err %v, started %d", err, len(st.got))
	}
}

func TestNothingIsStartedWithoutAQueue(t *testing.T) {
	r := startReq()
	r.Queue = ""
	tr, st := &stepStub{res: allow()}, &starterStub{}
	if err := (escalationStart{create: tstCreate, trust: tr, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, r); err == nil || len(st.got) != 0 || len(tr.reqs) != 0 {
		t.Fatalf("err %v, started %d, Trust asked %d times; want a refusal before anything is asked", err, len(st.got), len(tr.reqs))
	}
}
