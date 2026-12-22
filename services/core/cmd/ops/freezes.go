package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// freezeResolver resolves a compensation freeze as the tenant's own admin emitter login (A799, A802; INV-12, INV-20): in one transaction it reads, through freeze_clearing_decision_t (migration
// 0045), the decision's outcome, correlation and the freeze row it names, requires that the decision names exactly the row of the request, and appends CONTRADICTION_FREEZE_CLEARED as
// `admin`, the actor `admin:<certificate name>`, naming the row and the decision. The Record first: if the append fails nothing is cleared. The reader of the freeze (core) accepts the event
// only for a SET row it names (A802), so a row that does not exist clears nothing.
type freezeResolver struct {
	Logins   controlplane.Logins
	Appender *chain.Appender
	Timeout  time.Duration
}

var _ opslistener.FreezeResolver = freezeResolver{}

const eventFreezeCleared = "CONTRADICTION_FREEZE_CLEARED"

// Resolve implements opslistener.FreezeResolver. An error carries no tenant, row or decision.
func (f freezeResolver) Resolve(ctx context.Context, tenantID, correlationID, freezeEventID, decisionID string, c controlplane.Caller) error {
	if f.Logins == nil || f.Appender == nil || f.Timeout <= 0 {
		return errors.New("ops: the freeze resolver is not configured")
	}
	if c.Role != controlplane.RoleAdmin || c.PrincipalID == "" {
		return controlplane.ErrCaller
	}
	b, err := f.Logins.For(tenantID)
	if err != nil {
		return opslistener.ErrFreezeNotFound // a tenant with no login is the same answer as no decision
	}
	ctx, cancel := context.WithTimeout(ctx, f.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ops: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var outcome, corr string
	var named *string
	switch err := tx.QueryRow(ctx, `SELECT outcome, correlation_id, freeze_event_id FROM public.freeze_clearing_decision_t($1)`, decisionID).Scan(&outcome, &corr, &named); {
	case errors.Is(err, pgx.ErrNoRows):
		return opslistener.ErrFreezeNotFound
	case err != nil:
		return fmt.Errorf("ops: read the decision: %w", err)
	}
	if named == nil || *named != freezeEventID || (outcome != "ALLOW" && outcome != "ESCALATE") {
		return opslistener.ErrFreezeRefused
	}
	if _, err := f.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: adminIdentity, Actor: adminIdentity + ":" + c.PrincipalID,
		EventType: eventFreezeCleared, ObjectRef: freezeEventID, Payload: clearedPayload(freezeEventID, decisionID)}); err != nil {
		return fmt.Errorf("ops: append %s: %w", eventFreezeCleared, err)
	}
	return tx.Commit(ctx)
}

// clearedPayload is the payload of the clearing: the row, the decision, and cleared_by OPERATOR (A815): a person at the control plane lifted the freeze, on a decision's authority. The event
// carries the decision's own correlation (the investigation the decision belongs to), not the request's.
func clearedPayload(freezeEventID, decisionID string) map[string]any {
	return map[string]any{"freeze_event_id": freezeEventID, "decision_id": decisionID, "cleared_by": "OPERATOR"}
}
