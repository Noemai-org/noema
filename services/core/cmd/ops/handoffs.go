package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// handoffOpener is the opslistener.HandoffOpener of the ops process (EXE-18; REQ-TRU-010; INV-12, INV-17; A1891, A2021). The listener has verified the person's own token for this tenant, this handoff and
// this one-time ID (operator.Standard); here the one-time ID is spent in the transaction that opens the handoff: both happen or neither does. The kill switch is not read: it stops writes to a target, and a
// person may always take a matter over.
type handoffOpener struct {
	logins  modestore.Logins
	app     *chain.Appender
	clock   clock.Clock
	timeout time.Duration
}

var _ opslistener.HandoffOpener = (*handoffOpener)(nil)

// Open implements opslistener.HandoffOpener.
func (h *handoffOpener) Open(ctx context.Context, tenantID string, op modes.Operator, handoffRef string) (opslistener.HandoffOpening, error) {
	if h == nil || h.logins == nil || h.app == nil || h.clock == nil || h.timeout <= 0 {
		return opslistener.HandoffOpening{}, errors.New("ops: the handoff opener is not configured")
	}
	if op.TenantID != tenantID || op.TokenID == "" || !slices.Contains(op.Permissions, string(operatoraction.HandoffOpen)) {
		return opslistener.HandoffOpening{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not open a handoff"}
	}
	if op.Assurance != modes.AssuranceStepUp { // A2138.2: every action needs the fresh three-part login (the verifier sets STEP_UP only for it); nothing is written and the one-time ID is not spent
		return opslistener.HandoffOpening{}, &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "opening a handoff needs a fresh sign-in"}
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	o, first, err := h.write(ctx, op, handoffRef)
	switch {
	case errors.Is(err, openstore.ErrNotFound):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffNotFound
	case errors.Is(err, openstore.ErrShadow):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffShadow
	case errors.Is(err, openstore.ErrMode):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffMode
	case err != nil:
		return opslistener.HandoffOpening{}, err
	}
	return opslistener.HandoffOpening{HandoffRef: o.HandoffRef, OpenedBy: o.OpenedBy, OpenedAt: o.OpenedAt, First: first}, nil
}

func (h *handoffOpener) write(ctx context.Context, op modes.Operator, ref string) (o openstore.Opening, first bool, err error) {
	login, err := h.logins.For(op.TenantID)
	if err != nil {
		return openstore.Opening{}, false, fmt.Errorf("ops: no admin login for the tenant: %w", err)
	}
	tx, err := login.Begin(ctx)
	if err != nil {
		return openstore.Opening{}, false, fmt.Errorf("ops: begin: %w", err)
	}
	defer func() {
		if err != nil {
			rb, stop := context.WithTimeout(context.WithoutCancel(ctx), h.timeout)
			defer stop()
			_ = tx.Rollback(rb) // the first error is the one that matters
		}
	}()
	if err = modestore.SpendToken(ctx, tx, op, h.clock.Now().UTC()); err != nil {
		return openstore.Opening{}, false, err
	}
	if o, first, err = (&openstore.Store{Appender: h.app}).Open(ctx, tx, op.TenantID, op.PrincipalID, ref); err != nil {
		return openstore.Opening{}, false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return openstore.Opening{}, false, fmt.Errorf("ops: commit: %w", err)
	}
	return o, first, nil
}

// handoffRouteOf is the open route of the process: none without the person's-token settings (the listener serves the route only with an ActionVerifier), and then a nil interface, as modeRouteOf says.
func handoffRouteOf(clk clock.Clock, s settings, ps pools, app *chain.Appender) opslistener.HandoffOpener {
	return &handoffOpener{logins: modeLogins{p: ps}, app: app, clock: clk, timeout: s.switchTimeout}
}
