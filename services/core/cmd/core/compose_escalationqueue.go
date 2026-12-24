package main

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

// compose_escalationqueue.go is the queue port of an escalation case (STM-01; A918, A891, A660; REQ-TRU-006, REQ-TRU-010, REQ-STM-001; INV-12, INV-14, INV-16). The case's queue is the owner
// queue that the pack's priority routing gives the case's SLA phase: the phase trust/clocks computed at the escalating decision and the decision recorded. The source holds no queue, priority
// or phase of its own. A phase the routing does not list refuses (A660): there is no default queue and no default NORMAL. Any failure is orchestrator.ErrEscalationNoQueue, so nothing is started.

// slaPhaseReader reads the SLA phase recorded in a decision, for the tenant and the decision it is given, as the tenant's own login. The production reader (a later slice, with the decision's
// writer) reads what the decision recorded; it never computes a phase from the clock at read time.
type slaPhaseReader interface {
	SLAPhase(ctx context.Context, tenantID, decisionID string) (string, error)
}

// slaQueues is orchestrator.EscalationQueues over the recorded phase and the pack's routing.
type slaQueues struct {
	Phases  slaPhaseReader
	Routing clocks.PriorityLookup
}

// QueueFor gives the owner queue of the decision's SLA phase. The tenant is the session's only (INV-12).
func (q slaQueues) QueueFor(ctx context.Context, s orchestrator.Session, decisionID string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		return "", noQueue("the queue read needs a context deadline")
	}
	if q.Phases == nil || q.Routing == nil {
		return "", noQueue("the phase reader or the pack's routing is not wired")
	}
	if s.TenantID == "" || decisionID == "" {
		return "", noQueue("the session names no tenant or the escalation names no decision")
	}
	phase, err := q.Phases.SLAPhase(ctx, s.TenantID, decisionID)
	if err != nil {
		return "", noQueue("the decision's SLA phase could not be read: %v", err)
	}
	ev, err := clocks.Prioritise(clocks.Status{ClockID: "escalation", Phase: clocks.Phase(phase)}, "", q.Routing)
	if err != nil {
		return "", noQueue("%v", err)
	}
	if !ev.Reroute() {
		return "", noQueue("the routing of phase %s names no owner queue", phase)
	}
	return ev.OwnerQueue, nil
}

func noQueue(format string, args ...any) error {
	return fmt.Errorf("%w: %s", orchestrator.ErrEscalationNoQueue, fmt.Sprintf(format, args...))
}
