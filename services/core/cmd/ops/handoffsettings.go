package main

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	handoffsettings "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// handoffSettingChanger will choose where a tenant's handoffs go (TRU-25). Not built.
type handoffSettingChanger struct {
	verifier *operator.Verifier
	logins   modestore.Logins
	store    *handoffsettings.Store
	clock    clock.Clock
	timeout  time.Duration
}

// ChangeHandoffSetting implements opslistener.HandoffSettingChanger.
func (h *handoffSettingChanger) ChangeHandoffSetting(context.Context, string, string, string, contracts.HandoffSettingChangeRequestV1) (handoffsettings.Setting, error) {
	return handoffsettings.Setting{}, errors.New("ops: not built")
}

func handoffSettingRouteOf(Env, clock.Clock, settings, pools, *chain.Appender) (opslistener.HandoffSettingChanger, error) {
	return nil, nil
}
