package main

import (
	"context"
	"errors"

	handoffs "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// provisionHandoffs records that the tenant's handoffs stay in the operator console (A2046; REQ-TRU-010, REQ-AUD-001), on the login, keys and clock of the run's own store, with the CONFIG_CHANGED event an
// operator's change has. A tenant that has a setting keeps it.
func provisionHandoffs(ctx context.Context, store *modestore.Store, tenant, operator, correlationID string) error {
	login, err := store.Logins.For(tenant)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, store.Timeout)
	defer cancel()
	tx, err := login.Begin(ctx)
	if err != nil {
		return err
	}
	if _, _, err := (&handoffs.Store{Appender: store.Appender}).Provision(ctx, tx, tenant, operator, correlationID); err != nil {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), store.Timeout)
		defer cancel()
		return errors.Join(err, tx.Rollback(rctx))
	}
	return tx.Commit(ctx)
}
