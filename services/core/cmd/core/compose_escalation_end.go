package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// RCV-06, gap 4 (A1434, A1438; REQ-STM-001, REQ-STM-002, REQ-TRU-010; INV-07, INV-12, INV-30, AGENT-21): the end of an escalation case hands its investigation off. The move is ESCALATING to
// ESCALATED, the existing arrow "case verified, or handoff" (orchestrator/transitions.yaml), made through the orchestrator's own store, so INVESTIGATION_STATE_CHANGED is appended in the move's
// transaction with its existing payload and nothing more. The move says nothing of the case: whether it was created, routed or failed is on the Record in the case's own RECEIPT and VERDICT events.

// ErrEscalationEnd is every refusal of the end: no store for the tenant, a request outside the case's own investigation, or a move the table or the store refused. The text is fixed.
var ErrEscalationEnd = errors.New("cmd/core: the escalation's investigation cannot be ended")

// escalationEnds is workflows.InvestigationEnds over the worker's per-tenant orchestrator stores.
type escalationEnds struct {
	rec     *orchestratorRecorder
	machine *orchestrator.Machine
}

var _ workflows.InvestigationEnds = escalationEnds{}

func newEscalationEnds(rec *orchestratorRecorder) (escalationEnds, error) {
	tab, err := orchestrator.LoadTable()
	if err != nil || rec == nil {
		return escalationEnds{}, ErrEscalationEnd
	}
	return escalationEnds{rec: rec, machine: &orchestrator.Machine{Table: tab}}, nil
}

// EndEscalation moves the case's investigation to ESCALATED. The session is the one the tenant's own Record holds for the case's correlation (INV-12), and the investigation must be that
// correlation's and that principal's. An investigation that is no longer ESCALATING was ended already: nothing is written and moved is false.
func (e escalationEnds) EndEscalation(ctx context.Context, req workflows.EndRequest) (bool, error) {
	if e.rec == nil || e.machine == nil {
		return false, ErrEscalationEnd
	}
	store, err := e.rec.For(req.TenantID)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	rs, err := store.SessionByCorrelation(ctx, req.TenantID, req.CorrelationID)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	sess := orchestrator.Session{TenantID: req.TenantID, PrincipalID: rs.PrincipalID}
	snap, err := store.Read(ctx, sess, req.InvestigationID)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	if snap.CorrelationID != req.CorrelationID || snap.Principal != rs.PrincipalID {
		return false, fmt.Errorf("%w: the investigation is not the case's", ErrEscalationEnd)
	}
	if snap.State != "ESCALATING" {
		return false, nil
	}
	_, ch, err := e.machine.Apply(orchestrator.Investigation{ID: req.InvestigationID, State: snap.State, Version: snap.Version},
		orchestrator.Command{To: "ESCALATED", ExpectedVersion: snap.Version})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	if err := store.AppendChange(ctx, sess, ch); err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	return true, nil
}
