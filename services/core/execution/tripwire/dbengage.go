package tripwire

// The database Engager (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A828.5, A835, A866, A1002, interim): it engages a CAPABILITY or PRINCIPAL scope of the tenant of the execution login
// it holds, through kill_switch_scope_engage_t (migration 0121), which has no "off" argument. It cannot clear and it never engages the whole tenant: the whole tenant is the Record verifier's
// (record/verify), and the execution login has no path to it.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// Querier is the one call the engager needs of a pool or a transaction of the tenant's execution login.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ErrTenantScope: the engager does not engage the whole tenant, and the pack load refuses a rule that asks for it (A2155).
var ErrTenantScope = errors.New("tripwire: the whole tenant is not engaged by the execution login")

// ErrEngagerConfig: the engager has no querier or no timeout.
var ErrEngagerConfig = errors.New("tripwire: the engager is not configured")

// PGEngager is the Engager over the execution login of one tenant. Timeout bounds each call.
type PGEngager struct {
	Q       Querier
	Timeout time.Duration
}

// Engage engages the scope and returns the state it was in before. The statement does nothing unless the login is the named tenant's own: an engager composed over another tenant's login gives ErrTenant.
func (e *PGEngager) Engage(ctx context.Context, tenantID string, scope brake.Scope) (bool, error) {
	if scope.Kind == brake.Tenant {
		return false, ErrTenantScope
	}
	if _, err := brake.Parse(string(scope.Kind), scope.Key); err != nil {
		return false, err
	}
	if e == nil || e.Q == nil || e.Timeout <= 0 {
		return false, ErrEngagerConfig
	}
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	var previous bool
	if err := e.Q.QueryRow(ctx, `SELECT kill_switch_scope_engage_t($1, $2) WHERE decision_login_tenant() = $3`, string(scope.Kind), scope.Key, tenantID).Scan(&previous); errors.Is(err, pgx.ErrNoRows) {
		return false, ErrTenant
	} else if err != nil {
		return false, fmt.Errorf("tripwire: the scope could not be engaged: %w", err)
	}
	return previous, nil
}

var _ Engager = (*PGEngager)(nil)
