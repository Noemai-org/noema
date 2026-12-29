package opslistener

// The scoped brake's route (EXE-12; REQ-EXE-008, REQ-OPS-002, REQ-SEC-006; INV-03, INV-12; A866, A948, A2165): POST /v1/ops/tenants/{tenant}/brakes/{kind}/{key}:engage or :clear. Both need the operator
// certificate, as every route here does, so no agent, Trust or Execution identity reaches either action.
//
// A certificate alone may stop Noema and never restart it (A2165). An engage is the certificate's. A clear is the act of the person whose own token the request carries, bound to that tenant and that scope;
// a process with no operator settings knows no person, so it refuses every clear.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	engageSuffix = ":engage"
	clearSuffix  = ":clear"
)

// codePersonRequired answers a clear that a certificate alone asked for (A2165).
const codePersonRequired = "PERSON_REQUIRED"

// BrakeClearer verifies one operator's token and clears one scope, or with the TENANT kind the tenant's own switch (A2165, A2268). The person, the tenant, the permission and the freshness of the sign-in come from the verified token and from nothing else. It
// returns operator.ErrInvalid, operator.ErrNotForThisRequest, a *modes.Refusal for a person who may not, whose sign-in is not fresh or whose token was used, and any other error for a fault.
type BrakeClearer interface {
	Clear(ctx context.Context, tenantID, correlationID, bearerToken string, scope brake.Scope) error
}

// clearRefusals are the refusals of a clear this route answers, each with its status; any other is a fault.
var clearRefusals = map[modes.Code]int{modes.CodeNotPermitted: http.StatusForbidden, modes.CodeStepUpRequired: http.StatusForbidden, modes.CodeTokenReplayed: http.StatusConflict}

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

// changeScope engages a capability or a principal scope, or clears one for the person of the token. The scope is in the path; the request has no body and no reason code, and the answers are a closed set that names nothing.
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
	if !engage && !l.personAsked(w, r) {
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	if !engage {
		l.clear(w, r, tenantID, corr, scope, `{"kill_switch":false,"scope":"`+string(scope.Kind)+`"}`)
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

// clearSwitch clears the tenant's own switch for the person of the request's token (A2268), under the same rules as a scope.
func (l *Listener) clearSwitch(w http.ResponseWriter, r *http.Request) {
	tenantID, corr, _, ok := l.switchRequest(w, r, l.personAsked)
	if ok {
		l.clear(w, r, tenantID, corr, brake.Scope{Kind: brake.Tenant}, `{"kill_switch":false}`)
	}
}

// personAsked answers a clear that no person asked for: the process knows no person (it has no operator settings), or the request carries a certificate alone (A2165, A2268).
func (l *Listener) personAsked(w http.ResponseWriter, r *http.Request) bool {
	if l.cfg.BrakeClears == nil || len(r.Header.Values("Authorization")) == 0 {
		replyRefused(w, http.StatusForbidden, codePersonRequired, "a release needs a person's own sign-in; a certificate alone may stop and never release")
		return false
	}
	return true
}

// clear clears the tenant's switch or one scope for the person of the request's token. A token that is present and not accepted is a refusal: it never falls back to the certificate.
func (l *Listener) clear(w http.ResponseWriter, r *http.Request, tenantID, corr string, scope brake.Scope, cleared string) {
	tok, ok := bearerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	err := l.cfg.BrakeClears.Clear(r.Context(), tenantID, corr, tok, scope)
	var ref *modes.Refusal
	status, known := clearRefusals[modes.CodeOf(err)]
	switch {
	case err == nil:
		reply(w, http.StatusOK, cleared)
	case errors.Is(err, operator.ErrInvalid):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another action")
	case errors.As(err, &ref) && known:
		replyRefused(w, status, string(ref.Code), ref.Reason)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}
