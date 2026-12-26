package controlplane

// The scoped brake's two acts (EXE-12; REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11, INV-12; A835, A866, A1959, Founder decision D5): engage and clear one scope narrower than the tenant, through
// kill_switch_scope_apply_t on the tenant's admin emitter login. A change and its Record events, which name the operator and the scope, are one transaction (EC-E16); a repeat changes no state and
// appends nothing (A866).

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// Engage engages one scope and records KILL_SWITCH_CHANGED naming the caller, the scope's kind and its key. Engaging an engaged scope is allowed.
func (s *Switch) Engage(ctx context.Context, tenantID, correlationID string, sc brake.Scope, c Caller) error {
	if err := s.checkScope(sc, c); err != nil {
		return err
	}
	return s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return s.applyScope(ctx, tx, tenantID, correlationID, sc, c, true)
	})
}

// Disengage clears one scope and records KILL_SWITCH_CHANGED and SECURITY_EVENT KILL_SWITCH_CLEARED, both naming the operator and the scope. Only RoleAdmin may (A1959, D5); any other caller gets
// ErrForbidden and SECURITY_EVENT KILL_SWITCH_CLEAR_REFUSED, and nothing changes; if the refusal cannot be recorded it gets both errors. It never clears the tenant's own switch or another scope, and it
// brings no grant back: the clear moves the scope's mark, and a grant issued at or before it is not spent (migration 0123). Clearing a clear scope is allowed.
func (s *Switch) Disengage(ctx context.Context, tenantID, correlationID string, sc brake.Scope, c Caller) error {
	if err := s.checkScope(sc, c); err != nil {
		return err
	}
	if c.Role != RoleAdmin {
		werr := s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
			return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindRefused, scopePayload(sc, c, map[string]any{"requested": "clear"}))
		})
		return errors.Join(ErrForbidden, werr)
	}
	return s.inTx(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return s.applyScope(ctx, tx, tenantID, correlationID, sc, c, false)
	})
}

// checkScope refuses a caller that is not identified and a scope that is not a well-formed capability or principal: the tenant has its own switch.
func (s *Switch) checkScope(sc brake.Scope, c Caller) error {
	if err := s.check(c); err != nil {
		return err
	}
	if sc.Kind != brake.Capability && sc.Kind != brake.Principal {
		return fmt.Errorf("%w: only a capability or a principal scope is changed here", brake.ErrScope)
	}
	_, err := brake.Parse(string(sc.Kind), sc.Key)
	return err
}

func (s *Switch) applyScope(ctx context.Context, tx pgx.Tx, tenantID, correlationID string, sc brake.Scope, c Caller, on bool) error {
	if err := s.spend(ctx, tx, c); err != nil {
		return err
	}
	var previous bool
	if err := tx.QueryRow(ctx, `SELECT kill_switch_scope_apply_t($1, $2, $3)`, string(sc.Kind), sc.Key, on).Scan(&previous); err != nil {
		return fmt.Errorf("controlplane: the scope could not be changed: %w", err)
	}
	if previous == on {
		return nil // A866: a repeat changes nothing, so it writes no second Record row
	}
	if err := s.record(ctx, tx, tenantID, correlationID, c, eventChanged, "", scopePayload(sc, c, map[string]any{"kill_switch": on, "previous": previous})); err != nil {
		return err
	}
	if on {
		return nil
	}
	return s.record(ctx, tx, tenantID, correlationID, c, eventSecurity, kindCleared, scopePayload(sc, c, map[string]any{"previous": previous}))
}

func scopePayload(sc brake.Scope, c Caller, p map[string]any) map[string]any {
	p["role"], p["scope_kind"], p["scope_key"] = roleOf(c), string(sc.Kind), sc.Key
	return p
}
