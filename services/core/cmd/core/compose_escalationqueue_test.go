package main

// STM-01, A918 (REQ-TRU-006, REQ-TRU-010, REQ-STM-001; INV-12, INV-14, INV-16; A660, A891): the queue of an escalation case is the owner queue the pack's priority routing gives the case's SLA phase, as
// trust/clocks computed it at the escalating decision and the decision recorded it. A phase the routing does not list refuses; nothing defaults to a queue or to NORMAL. The session's tenant is the only
// tenant read. Every name starts with slq; fakes and the routing are SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

type slqPhases struct {
	phase  string
	err    error
	tenant string
	id     string
	calls  int
}

func (f *slqPhases) SLAPhase(_ context.Context, tenantID, decisionID string) (string, error) {
	f.calls++
	f.tenant, f.id = tenantID, decisionID
	return f.phase, f.err
}

type slqRouting map[string]clocks.Entry

func (r slqRouting) Lookup(phase string) (clocks.Entry, bool) {
	e, ok := r[phase]
	return e, ok
}

func slqRoutes() slqRouting {
	return slqRouting{
		"NOT_STARTED": {Priority: clocks.PriorityLow, OwnerQueue: "DISPUTES"},
		"RUNNING":     {Priority: clocks.PriorityNormal, OwnerQueue: "DISPUTES"},
		"AT_RISK":     {Priority: clocks.PriorityHigh, OwnerQueue: "FRAUD_REVIEW"},
		"BREACHED":    {Priority: clocks.PriorityHigh, OwnerQueue: "SETTLEMENT_OPS"},
	}
}

func slqDeadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

var slqSession = orchestrator.Session{TenantID: "ten_synthetic1", PrincipalID: "prn_synthetic1"}

// Each of the four phases routes to the queue the pack gives it, and the phase is read for the session's tenant and the escalating decision only.
func TestTheEscalationQueueIsTheOwnerQueueOfTheDecisionsSLAPhase(t *testing.T) {
	for phase, want := range map[string]string{"NOT_STARTED": "DISPUTES", "RUNNING": "DISPUTES", "AT_RISK": "FRAUD_REVIEW", "BREACHED": "SETTLEMENT_OPS"} {
		t.Run(phase, func(t *testing.T) {
			ph := &slqPhases{phase: phase}
			got, err := slaQueues{Phases: ph, Routing: slqRoutes()}.QueueFor(slqDeadline(t), slqSession, "dec_synthetic1")
			if err != nil || got != want {
				t.Fatalf("QueueFor = %q, %v; want %q", got, err, want)
			}
			if ph.tenant != "ten_synthetic1" || ph.id != "dec_synthetic1" || ph.calls != 1 {
				t.Errorf("the phase was read for %q %q (%d calls)", ph.tenant, ph.id, ph.calls)
			}
		})
	}
}

// A660: a phase the routing does not list refuses, with no default queue and no default priority. So does a phase that is not one of the four, an empty one, a failing reader, an entry with no queue,
// a missing port, no tenant, no decision and a context with no deadline. The refusal is ErrEscalationNoQueue and the queue is empty.
func TestAnEscalationQueueIsRefusedUnlessTheRoutingGivesOne(t *testing.T) {
	routes := slqRoutes()
	for name, c := range map[string]struct {
		q        slaQueues
		s        orchestrator.Session
		decision string
		noDL     bool
	}{
		"a phase the routing does not list":               {q: slaQueues{Phases: &slqPhases{phase: "AT_RISK"}, Routing: slqRouting{"RUNNING": routes["RUNNING"]}}, s: slqSession, decision: "dec_synthetic1"},
		"a phase that is not one of the four":             {q: slaQueues{Phases: &slqPhases{phase: "SOON"}, Routing: routes}, s: slqSession, decision: "dec_synthetic1"},
		"an empty phase":                                  {q: slaQueues{Phases: &slqPhases{phase: ""}, Routing: routes}, s: slqSession, decision: "dec_synthetic1"},
		"a failing phase reader":                          {q: slaQueues{Phases: &slqPhases{err: errors.New("db down")}, Routing: routes}, s: slqSession, decision: "dec_synthetic1"},
		"an entry that names no queue":                    {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}, Routing: slqRouting{"RUNNING": {Priority: clocks.PriorityNormal}}}, s: slqSession, decision: "dec_synthetic1"},
		"an entry whose queue is not of the pack's shape": {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}, Routing: slqRouting{"RUNNING": {Priority: clocks.PriorityNormal, OwnerQueue: "bad queue"}}}, s: slqSession, decision: "dec_synthetic1"},
		"no phase reader":                                 {q: slaQueues{Routing: routes}, s: slqSession, decision: "dec_synthetic1"},
		"no routing":                                      {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}}, s: slqSession, decision: "dec_synthetic1"},
		"a session with no tenant":                        {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}, Routing: routes}, s: orchestrator.Session{PrincipalID: "prn_synthetic1"}, decision: "dec_synthetic1"},
		"no decision":                                     {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}, Routing: routes}, s: slqSession},
		"a context with no deadline":                      {q: slaQueues{Phases: &slqPhases{phase: "RUNNING"}, Routing: routes}, s: slqSession, decision: "dec_synthetic1", noDL: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if !c.noDL {
				ctx = slqDeadline(t)
			}
			got, err := c.q.QueueFor(ctx, c.s, c.decision)
			if !errors.Is(err, orchestrator.ErrEscalationNoQueue) || got != "" {
				t.Errorf("QueueFor = %q, %v; want ErrEscalationNoQueue and no queue", got, err)
			}
		})
	}
}
