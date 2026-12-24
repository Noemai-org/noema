package opslistener

import (
	"context"
	"net/http"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
)

// HandoffSettingChanger verifies one operator's token and applies one choice of where the tenant's handoffs go (TRU-25; REQ-TRU-017; A1867; INV-12). The tenant is the route's and the request is the decoded
// handoff-setting-change-request.v1; the person, the tenant and the permission come from the verified token and from nothing else. It returns the version now in force, operator.ErrInvalid,
// operator.ErrNotForThisRequest, a *modes.Refusal, or any other error for a fault.
type HandoffSettingChanger interface {
	ChangeHandoffSetting(ctx context.Context, correlationID, tenantID, bearerToken string, req contracts.HandoffSettingChangeRequestV1) (settings.Setting, error)
}

// changeHandoffSetting is the one authenticated operator action that chooses a channel. The answer names no channel: the caller sent it, and a connector's name is the tenant's own data.
func (l *Listener) changeHandoffSetting(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
}

type settingAnswer struct {
	HandoffSetting string `json:"handoff_setting"`
	Version        int64  `json:"version"`
	Destination    string `json:"destination"`
}
