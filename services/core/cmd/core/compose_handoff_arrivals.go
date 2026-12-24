package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// handoffDeliverers are the capabilities whose achieved verdict is the delivery of a handoff. Today the escalation case is what is delivered; the pack's DELIVER_HANDOFF binding replaces this list
// when the old escalation path is retired (A1893).
var handoffDeliverers = []string{bridge.CapCreateEscalationCase}

// handoffArrivals is one round of the handoffs that arrived (EXE-18; REQ-TRU-010, REQ-VER-004; INV-04, INV-12, INV-30; A1869, A1879, A1891), on the cadence, deadline and page of the Outcome watch:
// Outcome verifies what can be verified on its own login, then the orchestrator moves the investigations whose handoff was verified from ESCALATING to ESCALATED on its own. It sends nothing. The
// zero value is a composition with no orchestrator recorder: it does nothing, and /readyz names that gap already.
type handoffArrivals struct {
	Verifiers map[string]*handoff.Verifier
	Ends      escalationEnds
}

func newHandoffArrivals(rec *orchestratorRecorder, pools map[string]*pgxpool.Pool, app *chain.Appender, rollback time.Duration) (handoffArrivals, error) {
	if rec == nil {
		return handoffArrivals{}, nil
	}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		return handoffArrivals{}, err
	}
	a := handoffArrivals{Verifiers: make(map[string]*handoff.Verifier, len(pools)), Ends: ends}
	for tenant, pool := range pools {
		a.Verifiers[tenant] = &handoff.Verifier{Pool: pool, Rec: app, Delivers: handoffDeliverers, RollbackTimeout: rollback}
	}
	return a, nil
}

// SweepDue is one tenant's round. A verification or a move that fails does not stop the others: what was verified in an earlier round still moves its investigation, and the errors are joined. A
// tenant with no verifier is an error, never another tenant's round.
func (a handoffArrivals) SweepDue(ctx context.Context, tenantID string, limit int) error {
	if a.Verifiers == nil {
		return nil
	}
	v, ok := a.Verifiers[tenantID]
	if !ok {
		return errNoGovernedTenant
	}
	_, verr := v.SweepDue(ctx, tenantID, limit)
	store, err := a.Ends.rec.For(tenantID)
	if err != nil {
		return errors.Join(verr, err)
	}
	due, err := store.ListHandedOff(ctx, tenantID, limit)
	errs := []error{verr, err}
	for _, d := range due {
		_, err := a.Ends.EndEscalation(ctx, workflows.EndRequest{TenantID: tenantID, CorrelationID: d.CorrelationID, InvestigationID: d.InvestigationID})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
