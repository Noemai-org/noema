package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	handoffsettings "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// handoffSettingChanger is the opslistener.HandoffSettingChanger of the ops process (TRU-25; REQ-TRU-017, REQ-AUD-001; INV-12; A1867): the token is verified here, against this tenant and this exact
// request. The token's once-only id, the Record event and the setting are written in one transaction of the tenant's admin login, or none of them is.
type handoffSettingChanger struct {
	verifier *operator.Verifier
	logins   modestore.Logins
	store    *handoffsettings.Store
	clock    clock.Clock
	timeout  time.Duration
}

var _ opslistener.HandoffSettingChanger = (*handoffSettingChanger)(nil)

// ChangeHandoffSetting implements opslistener.HandoffSettingChanger.
func (h *handoffSettingChanger) ChangeHandoffSetting(ctx context.Context, correlationID, tenantID, bearerToken string, req contracts.HandoffSettingChangeRequestV1) (handoffsettings.Setting, error) {
	if h == nil || h.verifier == nil || h.logins == nil || h.store == nil || h.clock == nil || h.timeout <= 0 {
		return handoffsettings.Setting{}, errors.New("ops: the handoff setting changer is not configured")
	}
	v, err := h.verifier.VerifyHandoffSetting(bearerToken, tenantID, req)
	if err != nil {
		return handoffsettings.Setting{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	b, err := h.logins.For(v.Operator.TenantID)
	if err != nil {
		return handoffsettings.Setting{}, fmt.Errorf("ops: no admin login for the tenant: %w", err)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return handoffsettings.Setting{}, fmt.Errorf("ops: begin: %w", err)
	}
	defer func() { // after a commit it does nothing
		undo, stop := context.WithTimeout(context.WithoutCancel(ctx), h.timeout)
		defer stop()
		_ = tx.Rollback(undo)
	}()
	// spent first: a replay is a replay whatever else is wrong with the request
	if err := modestore.SpendToken(ctx, tx, v.Operator, h.clock.Now().UTC()); err != nil {
		return handoffsettings.Setting{}, err
	}
	got, err := h.store.Set(ctx, tx, v.Operator.TenantID, v.Operator.PrincipalID, correlationID, req)
	switch {
	case errors.Is(err, handoffsettings.ErrStale):
		return handoffsettings.Setting{}, &modes.Refusal{Code: modes.CodeStaleVersion, Reason: "the setting changed since it was read"}
	case err != nil:
		return handoffsettings.Setting{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return handoffsettings.Setting{}, fmt.Errorf("ops: commit: %w", err)
	}
	return got, nil
}

// handoffSettingRouteOf is the route's changer: none, as a nil interface, without the operator settings, which the mode route shares.
func handoffSettingRouteOf(env Env, clk clock.Clock, s settings, ps pools, app *chain.Appender) (opslistener.HandoffSettingChanger, error) {
	if s.modes == nil {
		return nil, nil
	}
	ver, err := operatorVerifier(env, clk, s.modes)
	if err != nil {
		return nil, err
	}
	return &handoffSettingChanger{verifier: ver, logins: modeLogins{p: ps}, store: &handoffsettings.Store{Appender: app}, clock: clk, timeout: s.switchTimeout}, nil
}
