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

// handoffDeliverers are the capabilities whose achieved verdict is the delivery of a handoff: what the served packs declare, and the escalation case, which is what is delivered for a pack that declares
// none until the old escalation path is retired (A1893).
func handoffDeliverers(declared []string) []string {
	return append([]string{bridge.CapCreateEscalationCase}, declared...)
}

// handoffArrivals is one round of the handoffs that arrived (EXE-18; REQ-TRU-010, REQ-VER-004; INV-04, INV-12, INV-30; A1869, A1879, A1891), on the cadence, deadline and page of the Outcome watch:
// the courier does what is due for the handoffs that go to a channel, Outcome verifies what can be verified on its own login, then the orchestrator moves the investigations whose handoff was verified from ESCALATING to ESCALATED on its own. The
// zero value is a composition with no orchestrator recorder: it does nothing, and /readyz names that gap already.
type handoffArrivals struct {
	Verifiers map[string]*handoff.Verifier
	Ends      escalationEnds
	// Couriers is plugged in once the Execution side is built; until then nothing is delivered.
	Couriers *lateCouriers
}

func newHandoffArrivals(rec *orchestratorRecorder, pools map[string]*pgxpool.Pool, app *chain.Appender, rollback time.Duration, declared []string) (handoffArrivals, error) {
	if rec == nil {
		return handoffArrivals{}, nil
	}
	ends, err := newEscalationEnds(rec)
	if err != nil {
		return handoffArrivals{}, err
	}
	a := handoffArrivals{Verifiers: make(map[string]*handoff.Verifier, len(pools)), Ends: ends, Couriers: &lateCouriers{}}
	for tenant, pool := range pools {
		a.Verifiers[tenant] = &handoff.Verifier{Pool: pool, Rec: app, Delivers: handoffDeliverers(declared), RollbackTimeout: rollback}
	}
	return a, nil
}

// SweepDue is one tenant's round. A delivery, a verification or a move that fails does not stop the others: what was verified in an earlier round still moves its investigation, and the errors are joined. A
// tenant with no verifier is an error, never another tenant's round.
func (a handoffArrivals) SweepDue(ctx context.Context, tenantID string, limit int) error {
	if a.Verifiers == nil {
		return nil
	}
	v, ok := a.Verifiers[tenantID]
	if !ok {
		return errNoGovernedTenant
	}
	cerr := a.Couriers.SweepDue(ctx, tenantID, limit)
	_, verr := v.SweepDue(ctx, tenantID, limit)
	store, err := a.Ends.rec.For(tenantID)
	if err != nil {
		return errors.Join(cerr, verr, err)
	}
	due, err := store.ListHandedOff(ctx, tenantID, limit)
	errs := []error{cerr, verr, err}
	for _, d := range due {
		_, err := a.Ends.EndEscalation(ctx, workflows.EndRequest{TenantID: tenantID, CorrelationID: d.CorrelationID, InvestigationID: d.InvestigationID})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
