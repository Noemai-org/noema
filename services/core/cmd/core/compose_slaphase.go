package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

// compose_slaphase.go is the production reader of an escalation's SLA phase (STM-01; A1009, A918, A660; REQ-TRU-006, REQ-TRU-010, REQ-DATA-001; INV-12, INV-16). The phase is the one
// trust/clocks computed at the decision and Trust's login stored in the decision's plan-inputs row (migration 0058, `sla_phase`). The reader reads it for the tenant and the decision it is given,
// as that tenant's own login: the database binds the tenant to the login (decision_login_tenant), and the statement names the tenant as well. It never computes a phase from the clock.

// errSLAPhase is returned for a phase that cannot be read; the text is fixed and carries no value.
var errSLAPhase = errors.New("cmd/core: the SLA phase of the decision cannot be read")

// slaPhaseSQL reads the phase of the tenant's own decision from its plan-inputs row.
const slaPhaseSQL = `SELECT p.sla_phase FROM decision_plan_inputs p WHERE p.tenant_id = $1 AND p.decision_id = $2`

// phaseQuerier is the one method of a pool that the reader needs.
type phaseQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// storeSLAPhase is slaPhaseReader over the per-tenant pools: each tenant's own login, one that may read the plan-inputs row of its tenant.
type storeSLAPhase struct {
	pools map[string]phaseQuerier
}

var _ slaPhaseReader = storeSLAPhase{}

// SLAPhase reads the phase of the tenant's decision. A context with no deadline, no tenant or decision, a tenant with no pool, a decision with no row, a NULL phase, a phase that is not one of
// trust/clocks' four and any read failure are an error and no phase (fail closed).
func (s storeSLAPhase) SLAPhase(ctx context.Context, tenantID, decisionID string) (string, error) {
	if _, ok := ctx.Deadline(); !ok || tenantID == "" || decisionID == "" {
		return "", errSLAPhase
	}
	pool, ok := s.pools[tenantID]
	if !ok || pool == nil {
		return "", errSLAPhase
	}
	var phase *string
	if err := pool.QueryRow(ctx, slaPhaseSQL, tenantID, decisionID).Scan(&phase); err != nil || phase == nil {
		return "", errSLAPhase
	}
	switch clocks.Phase(*phase) {
	case clocks.NotStarted, clocks.Running, clocks.AtRisk, clocks.Breached:
		return *phase, nil
	}
	return "", fmt.Errorf("%w: the stored phase is not one of the four", errSLAPhase)
}
