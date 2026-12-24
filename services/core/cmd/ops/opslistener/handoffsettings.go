package opslistener

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// HandoffSettingChanger verifies one operator's token and applies one choice of where the tenant's handoffs go (TRU-25; REQ-TRU-017; A1867; INV-12). The tenant is the route's and the request is the decoded
// handoff-setting-change-request.v1; the person, the tenant and the permission come from the verified token and from nothing else. It returns the version now in force, operator.ErrInvalid,
// operator.ErrNotForThisRequest, a *modes.Refusal, or any other error for a fault.
type HandoffSettingChanger interface {
	ChangeHandoffSetting(ctx context.Context, correlationID, tenantID, bearerToken string, req contracts.HandoffSettingChangeRequestV1) (settings.Setting, error)
}

// changeHandoffSetting is the one authenticated operator action that chooses a channel. The answer names no channel: the caller sent it, and a connector's name is the tenant's own data.
func (l *Listener) changeHandoffSetting(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxModeChangeBody))
	if err != nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	req, err := settings.Parse(raw)
	if err != nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	got, err := l.cfg.HandoffSettings.ChangeHandoffSetting(r.Context(), corr, tenantID, tok, req)
	var ref *modes.Refusal
	switch {
	case err == nil:
		b, merr := json.Marshal(settingAnswer{HandoffSetting: "applied", Version: got.Version, Destination: string(got.Destination)})
		if merr != nil {
			reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
			return
		}
		reply(w, http.StatusOK, string(b))
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another change")
	case errors.As(err, &ref) && modeRefusals[ref.Code] != 0:
		replyRefused(w, modeRefusals[ref.Code], string(ref.Code), ref.Reason)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

type settingAnswer struct {
	HandoffSetting string `json:"handoff_setting"`
	Version        int64  `json:"version"`
	Destination    string `json:"destination"`
}
