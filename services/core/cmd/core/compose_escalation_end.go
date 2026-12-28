package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// RCV-06, gap 4 (A1434, A1438), as amended by A1869, A1879, A1882 and A1891 (EXE-18; REQ-STM-001, REQ-STM-002, REQ-TRU-010; INV-04, INV-07, INV-12, INV-30, AGENT-21): an investigation whose handoff
// Outcome verified is handed off. The move is ESCALATING to ESCALATED (orchestrator/transitions.yaml), made through the orchestrator's own store, so INVESTIGATION_STATE_CHANGED is appended in the move's
// transaction with its existing payload and nothing more. The move says that the handoff arrived in the console and nothing about the matter itself.

// ErrEscalationEnd is every refusal of the end: no store for the tenant, a request outside the action's own investigation, or a move the table or the store refused. The text is fixed.
var ErrEscalationEnd = errors.New("cmd/core: the escalation's investigation cannot be ended")

// endRequest asks for the move of one investigation to ESCALATED, if its handoff was verified.
type endRequest struct{ TenantID, CorrelationID, InvestigationID string }

// escalationEnds makes that move over the per-tenant orchestrator stores.
type escalationEnds struct {
	rec     *orchestratorRecorder
	machine *orchestrator.Machine
}

func newEscalationEnds(rec *orchestratorRecorder) (escalationEnds, error) {
	tab, err := orchestrator.LoadTable()
	if err != nil || rec == nil {
		return escalationEnds{}, ErrEscalationEnd
	}
	return escalationEnds{rec: rec, machine: &orchestrator.Machine{Table: tab}}, nil
}

// EndEscalation moves an investigation to ESCALATED when Outcome verified that its handoff arrived. With no verified handoff it stays ESCALATING, moved is false and there is no error; the watch's sweep
// (handoffArrivals) asks again. The session is the one the tenant's own Record holds for the correlation (INV-12), and the investigation must be that
// correlation's and that principal's. An investigation that is no longer ESCALATING was ended already: nothing is written and moved is false.
func (e escalationEnds) EndEscalation(ctx context.Context, req endRequest) (bool, error) {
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
		return false, fmt.Errorf("%w: the investigation is not the correlation's", ErrEscalationEnd)
	}
	if snap.State != "ESCALATING" {
		return false, nil
	}
	if arrived, err := store.HandoffArrived(ctx, req.TenantID, req.InvestigationID); err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	} else if !arrived {
		return false, nil
	}
	_, ch, err := e.machine.Apply(orchestrator.Investigation{ID: req.InvestigationID, State: snap.State, Version: snap.Version},
		orchestrator.Command{To: "ESCALATED", ExpectedVersion: snap.Version})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	if err := store.AppendChange(ctx, sess, ch); errors.Is(err, orchestrator.ErrStaleVersion) {
		return false, nil // two sweeps may ask at once: the other one moved it, or a newer handoff took its place. Nothing was written here.
	} else if err != nil {
		return false, fmt.Errorf("%w: %w", ErrEscalationEnd, err)
	}
	return true, nil
}
