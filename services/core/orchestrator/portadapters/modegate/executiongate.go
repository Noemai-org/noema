package modegate

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// ExecutionGate is controller.ModeGate (E6b) over one tenant's own execution login.
type ExecutionGate struct {
	q     Querier
	clock clock.Clock
}

var _ controller.ModeGate = (*ExecutionGate)(nil)

// NewExecutionGate builds the gate for one tenant's execution pool. Row security binds every read to that tenant, so the gate can see no other tenant's binding or setting.
func NewExecutionGate(q Querier, clk clock.Clock) (*ExecutionGate, error) {
	if q == nil || clk == nil {
		return nil, ErrConfig
	}
	return &ExecutionGate{q: q, clock: clk}, nil
}

// Check implements controller.ModeGate. A grant with no binding, a binding of another tenant or capability than the grant's, or of another version than the setting now, is ModeChanged; a missing
// setting or one no longer in force is ModeInactive; a read that cannot be made is an error (the controller voids the grant: unreadable counts as refused).
func (g *ExecutionGate) Check(ctx context.Context, gr controller.Grant) (controller.ModeAnswer, error) {
	if g == nil || g.q == nil || g.clock == nil {
		return "", ErrConfig
	}
	return g.check(ctx, g.q, gr)
}

// CheckIn is the ModeReader of the grant store's spend (cmd/core gives it this gate): the same question by the same rules, read in the transaction that spends the grant.
func (g *ExecutionGate) CheckIn(ctx context.Context, tx pgx.Tx, gr controller.Grant) (controller.ModeAnswer, error) {
	if g == nil || tx == nil || g.clock == nil {
		return "", ErrConfig
	}
	return g.check(ctx, tx, gr)
}

func (g *ExecutionGate) check(ctx context.Context, q Querier, gr controller.Grant) (controller.ModeAnswer, error) {
	var b modes.Binding
	var eff string
	err := q.QueryRow(ctx, `SELECT tenant_id, capability_id, segment, config_version, effective_mode FROM grant_mode_binding WHERE tenant_id = $1 AND grant_id = $2`, gr.TenantID, gr.GrantID).
		Scan(&b.TenantID, &b.CapabilityID, &b.Segment, &b.ConfigVersion, &eff)
	if errors.Is(err, pgx.ErrNoRows) {
		return controller.ModeChanged, nil // no binding: the grant was not issued under a setting (fail closed)
	}
	if err != nil {
		return "", fmt.Errorf("modegate: the binding could not be read: %w", err)
	}
	if b.Effective, err = modes.ParseMode(eff); err != nil || b.TenantID != gr.TenantID || b.CapabilityID != gr.CapabilityID {
		return controller.ModeChanged, nil
	}
	cfg, err := currentConfig(ctx, q, b.TenantID, b.CapabilityID, b.Segment)
	if err != nil {
		return "", err
	}
	switch modes.CodeOf(modes.RevalidateDispatch(b, cfg, g.clock.Now())) {
	case "":
		return controller.ModeInForce, nil
	case modes.CodeNoConfig, modes.CodeModeInsufficient:
		return controller.ModeInactive, nil
	}
	return controller.ModeChanged, nil
}
