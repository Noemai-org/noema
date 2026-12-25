package opslistener

// The scoped brake's route (EXE-12; REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-12; A866, A948, A1959): POST /v1/ops/tenants/{tenant}/brakes/{kind}/{key}:engage or :clear. The operator is the
// verified certificate's name, as on every route here, so no agent, Trust or Execution identity reaches either action.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
)

const (
	engageSuffix = ":engage"
	clearSuffix  = ":clear"
)

// scopeOf reads the scope and the action of the path. ok is false for any other kind, key or action.
func scopeOf(kind, keyAction string) (scope brake.Scope, engage, ok bool) {
	key, engage := strings.CutSuffix(keyAction, engageSuffix)
	if !engage {
		var isClear bool
		if key, isClear = strings.CutSuffix(keyAction, clearSuffix); !isClear {
			return brake.Scope{}, false, false
		}
	}
	kinds := map[string]brake.Kind{"capability": brake.Capability, "principal": brake.Principal}
	scope, err := brake.Parse(string(kinds[kind]), key)
	return scope, engage, err == nil
}

// changeScope engages or clears a capability or a principal scope. The scope is in the path; the request has no body and no reason code, and the answers are a closed set that names nothing.
func (l *Listener) changeScope(w http.ResponseWriter, r *http.Request) {
	caller, ok := l.callerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	scope, engage, ok := scopeOf(r.PathValue("kind"), r.PathValue("keyaction"))
	if !tenantRe.MatchString(tenantID) || !ok || hasBody(r) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	act, state, kind := l.cfg.Brakes.Disengage, "false", operatoraction.BrakeClear
	if engage {
		act, state, kind = l.cfg.Brakes.Engage, "true", operatoraction.BrakeEngage
	}
	caller, ok = l.actor(w, r, tenantID, corr, kind, operatoraction.BrakeParams(r.PathValue("kind"), scope.Key), caller)
	if !ok {
		return
	}
	switch err := act(r.Context(), tenantID, corr, scope, caller); {
	case personErr(w, err):
	case err == nil:
		reply(w, http.StatusOK, `{"kill_switch":`+state+`,"scope":"`+string(scope.Kind)+`"}`)
	case errors.Is(err, controlplane.ErrForbidden):
		reply(w, http.StatusForbidden, `{"error":"forbidden"}`)
	case errors.Is(err, controlplane.ErrCaller):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
