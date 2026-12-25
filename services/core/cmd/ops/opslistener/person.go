package opslistener

// A person's own act on the ops listener (UI-08 slice 2; REQ-TRU-017, REQ-EXE-008, REQ-SEC-004, REQ-SEC-006; INV-12, INV-16; A2021, A2022, A2023).
//
// The listener's client certificate says which backend is calling and nothing about who. A stop may be made with the certificate alone (a break-glass stop must not wait for a person); a release
// (the tenant's switch or a scoped brake) never may: it needs a person's own standard sign-in token, bound to that exact action and a one-time ID, with a FRESH sign-in. When a request names a
// one-time ID (the Noema-Action-Id header) or carries a token, the person's token is read and the identity, the permission and the freshness are the token's; a token that is present and not
// accepted is a refusal and never falls back to the certificate. A request with neither is the certificate-alone path, exactly as before.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// ActionVerifier verifies a person's own token for one exact action of one tenant (operator.Standard implements it).
type ActionVerifier interface {
	VerifyAction(token, tenantID string, a operatoraction.Action) (operator.Verified, error)
}

// ClearRefusalRecorder records a release that was asked for and refused, for a closed reason, in the Record (*controlplane.Switch implements it). Optional: without it the refusal is still made.
type ClearRefusalRecorder interface {
	RecordClearRefused(ctx context.Context, tenantID, correlationID string, c controlplane.Caller, reason string) error
}

// VerifiedModeChanger applies a mode change for an operator that a verified standard token proved (the new form). The legacy ModeChanger verifies its own token; this one is given the verified
// operator and takes nothing else from the request.
type VerifiedModeChanger interface {
	ChangeVerified(ctx context.Context, correlationID, tenantID string, op modes.Operator, req contracts.ModeChangeRequestV1) (ModeChange, error)
}

// ModeViews are the two read-only routes: what a mode change would do, and the facts of each capability (A2025). They write nothing.
type ModeViews interface {
	Preview(ctx context.Context, tenantID string, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error)
	Facts(ctx context.Context, tenantID string) (opsview.FactsAnswer, error)
}

// personAct is the result of reading a person's token: whether the request named one, whether it was accepted, and what it proved.
type personAct struct {
	present bool
	ok      bool
	v       operator.Verified
	caller  controlplane.Caller
}

// person reads the person's token of a request for one action. When it returns present and not ok, the answer has been written. The caller never reads a header or a certificate for the person.
func (l *Listener) person(w http.ResponseWriter, r *http.Request, tenantID string, kind operatoraction.Kind, params map[string]any) personAct {
	auth, ids := r.Header.Values("Authorization"), r.Header.Values(opsview.ActionIDHeader)
	if len(ids) == 0 { // the one-time ID is what opts a request into the person's path: a stray Authorization header on a stop changes nothing (INV-12: identity is the certificate's, or the token's when the ID names one)
		return personAct{}
	}
	bad := func(code int, body string) personAct {
		reply(w, code, body)
		return personAct{present: true}
	}
	if len(ids) != 1 || len(auth) == 0 {
		return bad(http.StatusBadRequest, `{"error":"bad_request"}`)
	}
	act, err := operatoraction.New(kind, tenantID, ids[0], params)
	if err != nil {
		return bad(http.StatusBadRequest, `{"error":"bad_request"}`)
	}
	tok, ok := bearerOf(r)
	if !ok || l.cfg.Actions == nil {
		return bad(http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	}
	v, err := l.cfg.Actions.VerifyAction(tok, tenantID, act)
	switch {
	case err == nil:
	case errors.Is(err, operator.ErrNotPermitted):
		replyRefused(w, http.StatusForbidden, opsview.CodeNotPermitted, "the person may not do this")
		return personAct{present: true}
	case errors.Is(err, operator.ErrNotForThisRequest):
		replyRefused(w, http.StatusForbidden, codeTokenNotForRequest, "the token is for another tenant or another action")
		return personAct{present: true}
	default:
		return bad(http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	}
	sub := strings.TrimPrefix(v.Operator.PrincipalID, "operator:")
	if sub == v.Operator.PrincipalID || sub == "" || v.Operator.TokenID != act.OneTimeID || v.Operator.TenantID != tenantID {
		return bad(http.StatusUnauthorized, `{"error":"not_authenticated"}`) // a verifier that returns another person's shape or another action's ID is not trusted
	}
	return personAct{present: true, ok: true, v: v, caller: controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: sub, Person: &controlplane.Person{TokenID: v.Operator.TokenID}}}
}

// refuseClear answers a release that is not allowed: a closed reason, the Record of the refusal and nothing changed.
func (l *Listener) refuseClear(w http.ResponseWriter, r *http.Request, tenantID, corr string, c controlplane.Caller, code, reason string) {
	if l.cfg.ClearRefusals != nil {
		_ = l.cfg.ClearRefusals.RecordClearRefused(r.Context(), tenantID, corr, c, code) // the refusal stands whether or not the Record could take its note
	}
	replyRefused(w, http.StatusForbidden, code, reason)
}

// personErr maps what the control plane says about a person's act to the closed answers of the route.
func personErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, controlplane.ErrTokenReplayed):
		replyRefused(w, http.StatusConflict, opsview.CodeTokenReplayed, "the one-time ID of this action has been used")
		return true
	}
	return false
}

// previewRoute answers what a mode change would do. The certificate says which backend asks; the request is a mode-change-request.v1 and names neither a tenant nor a person.
func (l *Listener) previewRoute(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	req, ok := l.readModeRequest(w, r)
	if !ok {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	p, err := l.cfg.Views.Preview(r.Context(), tenantID, req)
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	if p.CappedBy == nil {
		p.CappedBy = []string{}
	}
	replyJSON(w, p)
}

// factsRoute answers the facts of each capability the pack declares. It takes no body.
func (l *Listener) factsRoute(w http.ResponseWriter, r *http.Request) {
	if _, ok := l.callerOf(r); !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || hasBody(r) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	f, err := l.cfg.Views.Facts(r.Context(), tenantID)
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	if f.Capabilities == nil {
		f.Capabilities = []opsview.Facts{}
	}
	replyJSON(w, f)
}

// actor decides who a stop or a release is made by. A stop (brake.engage) with no token is the certificate's, as it always was. A release (brake.clear) with no token is refused and recorded (A2023);
// with a token it needs the token's person to have signed in fresh (STEP_UP). A request that carries a token or a one-time ID is the person's, and the token is never set aside for the certificate.
// It returns the caller to act as; when ok is false the answer has been written.
func (l *Listener) actor(w http.ResponseWriter, r *http.Request, tenantID, corr string, kind operatoraction.Kind, params map[string]any, cert controlplane.Caller) (controlplane.Caller, bool) {
	p := l.person(w, r, tenantID, kind, params)
	switch {
	case p.present && !p.ok:
		return controlplane.Caller{}, false
	case !p.present && kind == operatoraction.BrakeClear:
		l.refuseClear(w, r, tenantID, corr, cert, opsview.CodePersonRequired, "a release needs a person's own sign-in; a certificate alone may stop and never release")
		return controlplane.Caller{}, false
	case !p.present:
		return cert, true
	case kind == operatoraction.BrakeClear && p.v.Operator.Assurance != modes.AssuranceStepUp:
		l.refuseClear(w, r, tenantID, corr, p.caller, opsview.CodeStepUpRequired, "a release needs a fresh sign-in")
		return controlplane.Caller{}, false
	}
	return p.caller, true
}
