package opslistener

// The scoped brake's route (EXE-12; REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-12; A866, A948, A2165): POST /v1/ops/tenants/{tenant}/brakes/{kind}/{key}:engage or :clear. The operator is the
// verified certificate's name, as on every route here, so no agent, Trust or Execution identity reaches either action.
//
// A certificate alone may stop Noema and never restart it (A2165): a clear needs the person's own fresh sign-in, which this process cannot read yet (UI-08 brings it). Until then every clear is refused.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

const (
	engageSuffix = ":engage"
	clearSuffix  = ":clear"
)

// codePersonRequired answers a clear that a certificate alone asked for (A2165).
const codePersonRequired = "PERSON_REQUIRED"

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

// changeScope engages a capability or a principal scope, and refuses to clear one. The scope is in the path; the request has no body and no reason code, and the answers are a closed set that names nothing.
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
	if !engage {
		replyRefused(w, http.StatusForbidden, codePersonRequired, "a release needs a person's own sign-in; a certificate alone may stop and never release")
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	switch err := l.cfg.Brakes.Engage(r.Context(), tenantID, corr, scope, caller); {
	case err == nil:
		reply(w, http.StatusOK, `{"kill_switch":true,"scope":"`+string(scope.Kind)+`"}`)
	case errors.Is(err, controlplane.ErrForbidden):
		reply(w, http.StatusForbidden, `{"error":"forbidden"}`)
	case errors.Is(err, controlplane.ErrCaller):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
