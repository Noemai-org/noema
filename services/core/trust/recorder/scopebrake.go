package recorder

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// refuseIfScopeEngaged is the scoped brake's refusal at issue (EXE-12; REQ-EXE-008, REQ-OPS-002; INV-03, INV-12; A835, A866). While a scope of the caller's tenant that covers a step of the
// decision is engaged (the step's capability, or the step's principal), no grant is issued: it returns ErrWritesDisabled, as the tenant's kill switch does, before anything is written. The scopes
// are the tenant's own (row security on the login's tenant, migration 0073), read on the caller's transaction at the write. The plan is bound as a whole, so one covered step refuses all of it.
// A scope that cannot be read is an error, never "not engaged". The tenant's own switch is read by the caller of this function; the spend at Execution rechecks both (A835).
func refuseIfScopeEngaged(ctx context.Context, tx pgx.Tx, tenantID string, steps []grants.Step) error {
	capabilities := make([]string, 0, len(steps))
	principals := make([]string, 0, len(steps))
	for _, s := range steps {
		capabilities = append(capabilities, s.CapabilityID)
		principals = append(principals, s.PrincipalID)
	}
	var covered bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM kill_switch_scope WHERE tenant_id = $1 AND engaged
		AND ((scope_kind = 'CAPABILITY' AND scope_key = ANY($2)) OR (scope_kind = 'PRINCIPAL' AND scope_key = ANY($3))))`, tenantID, capabilities, principals).Scan(&covered); err != nil {
		return fmt.Errorf("%sread the scoped brake: %w", errPrefix, err)
	}
	if covered {
		return ErrWritesDisabled
	}
	return nil
}
