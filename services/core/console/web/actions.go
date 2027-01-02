package web

// The first write path of the console (UI-08 slice 2; REQ-TRU-017, REQ-SEC-001, REQ-EXE-008; INV-12, INV-16; A2021 to A2023, A1905; design note 5.3 and 6.3): start an action, return from the enterprise's
// identity provider, confirm it. The page writes nothing itself: a stop, a release and a mode change are all made by the ops process, with the person's own token, once.
//
//	POST /console/v1/actions          start (session, CSRF; the role and the group's permissions allow the kind) -> console-action-start.v1, and the action cookie
//	GET  /console/v1/actions/callback the provider's return (the action cookie only; the session cookie is SameSite=Strict and is not sent on this navigation) -> a redirect, never a body
//	POST /console/v1/actions/confirm  confirm (session, CSRF) -> console-mode-change-result.v1 or console-action-result.v1, once
//
// The callback has no side effect on Noema: it keeps the person's token for one confirmation. The write happens in the confirmation, which is a POST with the session and the CSRF value.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
)

type startBody struct {
	Kind         string `json:"kind"`
	CapabilityID string `json:"capability_id"`
	Mode         string `json:"mode"`
	HandoffRef   string `json:"handoff_ref"`
	RequestID    string `json:"request_id"`
	Response     string `json:"response"`
}

func decodeStart(b []byte) (startBody, bool) {
	var in startBody
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return in, false
	}
	return in, true
}

func (h *handler) startAction(w http.ResponseWriter, r *http.Request) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if len(s.Role.ActionsFor(s.Permissions)) == 0 { // a role with nothing to start gets the one answer, before anything is asked of the request
		h.notFound(w)
		return
	}
	body, ok := h.write(w, r, s)
	if !ok {
		return
	}
	in, ok := decodeStart(body)
	if !ok {
		h.notFound(w)
		return
	}
	var kind operatoraction.Kind
	switch in.Kind {
	case "mode.change", "brake.engage", "brake.clear", "handoff.open", "approval.answer":
		kind = operatoraction.Kind(in.Kind)
	default:
		h.notFound(w)
		return
	}
	permitted := false
	for _, a := range s.Role.ActionsFor(s.Permissions) {
		permitted = permitted || string(a) == in.Kind
	}
	approval := kind == operatoraction.ApprovalAnswer
	if !permitted || (approval && (!h.approvalsOn() || !requestRe.MatchString(in.RequestID) || (in.Response != "ACCEPT" && in.Response != "DECLINE") || in.CapabilityID != "" || in.Mode != "" || in.HandoffRef != "")) ||
		(!approval && (in.RequestID != "" || in.Response != "")) || (kind != operatoraction.ModeChange && (in.CapabilityID != "" || in.Mode != "")) || (kind == operatoraction.HandoffOpen) != (in.HandoffRef != "") || (in.HandoffRef != "" && !handoffRefRe.MatchString(in.HandoffRef)) {
		h.notFound(w)
		return
	}
	start := actions.Start{Kind: kind, CapabilityID: in.CapabilityID, Mode: in.Mode, ScopeKind: "tenant", HandoffRef: in.HandoffRef}
	if approval {
		code, bound, ok := h.answerable(r.Context(), in.RequestID)
		if !ok {
			h.unavailable(w, "answer")
			return
		}
		if code != "" { // not waiting: one refusal in plain words and no sign-in is asked
			h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "result": "REFUSED", "redirect_to": nil, "fresh_login": false, "refused": map[string]any{"code": code, "text": refusalText(code)}}, &contracts.ConsoleActionStartV1{})
			return
		}
		start.RequestID, start.Response, start.PacketHash, start.BindingHash, start.DecisionID = in.RequestID, in.Response, bound.packetHash, bound.bindingHash, bound.decisionID
	}
	st, err := h.c.Actions.Start(r.Context(), s.Subject, token, start)
	if err != nil {
		h.notFound(w)
		return
	}
	out := map[string]any{"schema_version": "1.0", "result": "REDIRECT", "redirect_to": st.RedirectTo, "fresh_login": st.Fresh, "refused": nil}
	if st.RefusedCode != "" {
		out = map[string]any{"schema_version": "1.0", "result": "REFUSED", "redirect_to": nil, "fresh_login": st.Fresh, "refused": map[string]any{"code": st.RefusedCode, "text": refusalText(st.RefusedCode)}}
	} else {
		http.SetCookie(w, &http.Cookie{Name: actionCookieName, Value: st.CookieValue, Path: "/", MaxAge: h.cookie.loginMaxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	h.send(w, http.StatusOK, out, &contracts.ConsoleActionStartV1{})
}

// actionFailed is the one answer to a sign-in for an action that is not accepted, whatever the cause: a redirect with no cause in it.
func (h *handler) actionFailed(w http.ResponseWriter, reason string) {
	h.c.Log.Info("an action sign-in was not accepted", "reason", reason)
	h.clearCookie(w, actionCookieName, http.SameSiteLaxMode)
	w.Header().Set("Location", "/?action=failed")
	w.WriteHeader(http.StatusSeeOther)
}

func (h *handler) actionCallback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(actionCookieName)
	if err != nil {
		h.actionFailed(w, "no_action_cookie")
		return
	}
	q := r.URL.Query()
	if q.Has("error") {
		_, _ = h.c.Actions.Callback(r.Context(), c.Value, "", "") // spends the sign-in under this reference: an error from the provider ends the action
		h.actionFailed(w, "provider")
		return
	}
	kind, err := h.c.Actions.Callback(r.Context(), c.Value, q.Get("state"), q.Get("code"))
	if err != nil {
		reason := "sign_in"
		if errors.Is(err, actions.ErrNotFresh) {
			reason = "not_fresh"
		}
		h.actionFailed(w, reason)
		return
	}
	h.clearCookie(w, actionCookieName, http.SameSiteLaxMode)
	to := "/?action=ready&kind=" + string(kind)
	switch kind {
	case operatoraction.ModeChange:
		to = "/capabilities?action=ready&kind=" + string(kind)
	case operatoraction.HandoffOpen:
		to = "/handoffs?action=ready&kind=" + string(kind)
	case operatoraction.ApprovalAnswer:
		to = "/approvals?action=ready&kind=" + string(kind)
	case operatoraction.HeldOverride, operatoraction.HeldDecide:
		to = "/actions?action=ready&kind=" + string(kind)
	}
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusSeeOther)
}

func (h *handler) confirmAction(w http.ResponseWriter, r *http.Request) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if len(s.Role.ActionsFor(s.Permissions)) == 0 && !heldPermitted(s.Role, s.Permissions) {
		h.notFound(w)
		return
	}
	if _, ok := h.write(w, r, s); !ok {
		return
	}
	out, err := h.c.Actions.Confirm(r.Context(), token)
	switch {
	case errors.Is(err, actions.ErrNoAction):
		h.notFound(w)
		return
	case err != nil:
		h.c.Log.Warn("an action could not be confirmed", "reason", "ops")
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "We could not confirm the result. Look at the current state before you try again: the change may have been made.", false)
		return
	}
	if out.Mode != nil {
		h.sendModeResult(w, *out.Mode)
		return
	}
	if out.Handoff != nil {
		h.sendHandoffResult(w, *out.Handoff, s.Subject)
		return
	}
	if out.Approval != nil {
		h.sendApprovalResult(w, *out.Approval)
		return
	}
	if out.Held != nil {
		h.sendHeldResult(w, *out.Held)
		return
	}
	h.sendBrakeResult(w, out.Kind, *out.Brake)
}

func (h *handler) sendModeResult(w http.ResponseWriter, a opsclient.ModeAnswer) {
	if !a.Applied {
		h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "result": "REFUSED", "applied": nil, "refused": map[string]any{"code": a.RefusedCode, "text": refusalText(a.RefusedCode)}}, &contracts.ConsoleModeChangeResultV1{})
		return
	}
	h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "result": "APPLIED", "refused": nil,
		"applied": map[string]any{"config_version": a.Version, "change": a.Change, "effective_mode": a.EffectiveMode, "capped_by": nonNil(a.CappedBy)}}, &contracts.ConsoleModeChangeResultV1{})
}

// brakeRefusals are the codes console-action-result.v1 allows; any other code of the ops process reads as "not permitted".
var brakeRefusals = map[string]bool{"NOT_PERMITTED": true, "STEP_UP_REQUIRED": true, "TOKEN_REPLAYED": true, "TOKEN_NOT_FOR_REQUEST": true, "INVALID_CONFIG": true}

func (h *handler) sendBrakeResult(w http.ResponseWriter, kind operatoraction.Kind, a opsclient.BrakeAnswer) {
	if !a.Applied {
		code := a.RefusedCode
		if !brakeRefusals[code] {
			code = "NOT_PERMITTED"
		}
		h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": string(kind), "result": "REFUSED", "text": "Nothing changed.", "refused": map[string]any{"code": code, "text": refusalText(code)}}, &contracts.ConsoleActionResultV1{})
		return
	}
	text := "Decurrent is stopped. Nothing new is sent until a person releases it."
	if kind == operatoraction.BrakeClear {
		text = "Decurrent is released. Nothing that was held is sent again by this."
	}
	h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": string(kind), "result": "APPLIED", "text": text, "refused": nil}, &contracts.ConsoleActionResultV1{})
}

// handoffRefusals are the codes of console-action-result.v1 for the opening of a handoff and the words of each. They name no tenant, person or check; the SHADOW sentence is the plain reason A2024 asks for.
var handoffRefusals = map[string]string{
	"NOT_PERMITTED":         "You may not open handoffs.",
	"STEP_UP_REQUIRED":      "Your sign-in for this action has ended. Sign in again, then try again.",
	"TOKEN_REPLAYED":        "That sign-in was already used. Try again.",
	"TOKEN_NOT_FOR_REQUEST": "That sign-in is for another person or another action. Nothing was changed. Try again.",
	"HANDOFF_IN_SHADOW":     "This handoff was made in SHADOW. Nothing was handed off, so there is nothing to open.",
	"HANDOFF_NOT_OPENABLE":  "This handoff cannot be opened: it was decided in no mode in which a matter is handed off.",
	"NOT_FOUND":             "This is unavailable.",
}

func (h *handler) sendHandoffResult(w http.ResponseWriter, a opsclient.HandoffAnswer, subject string) {
	if !a.Opened {
		code := a.RefusedCode
		text, known := handoffRefusals[code]
		if !known {
			code, text = "NOT_PERMITTED", handoffRefusals["NOT_PERMITTED"]
		}
		h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": "handoff.open", "result": "REFUSED", "text": "Not opened.", "refused": map[string]any{"code": code, "text": text}}, &contracts.ConsoleActionResultV1{})
		return
	}
	who := handoffOperator(a.By, subject)
	by := who + " opened"
	if who == "You" {
		by = "You opened"
	}
	if a.First {
		h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": "handoff.open", "result": "APPLIED", "text": by + " this handoff at " + a.At.UTC().Format("15:04") + " UTC.", "refused": nil}, &contracts.ConsoleActionResultV1{})
		return
	}
	h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": "handoff.open", "result": "UNCHANGED", "text": by + " it at " + a.At.UTC().Format("15:04") + " UTC. Nothing was changed.", "refused": nil}, &contracts.ConsoleActionResultV1{})
}

// answerBinding is what an answer's step-up is bound to, all of it from the stored request and its stored packet and none from the person: the hash of the stored packet, the request's binding hash and
// the decision the packet names (A2305).
type answerBinding struct{ packetHash, bindingHash, decisionID string }

// answerable says whether a request can be answered now, as the database reads it: a code of the refusal when it cannot (NOT_WAITING: answered before, replaced, not the tenant's, not there; REQUEST_EXPIRED),
// and what the sign-in will be bound to. ok is false when the request could not be read, or its packet is not the tenant's, the request's and the stored hash's, or the request has no binding or no decision.
func (h *handler) answerable(ctx context.Context, id string) (code string, bound answerBinding, ok bool) {
	f, _, found, err := h.c.Approvals.Approval(ctx, id)
	if err != nil {
		return "", answerBinding{}, false
	}
	if !found {
		return "NOT_WAITING", answerBinding{}, true
	}
	switch derive.ApprovalOf(f) {
	case derive.AwaitingDecision:
	case derive.ApprovalExpired:
		return "REQUEST_EXPIRED", answerBinding{}, true
	default:
		return "NOT_WAITING", answerBinding{}, true
	}
	pkt, ok := h.verifiedPacket(f)
	if !ok || !hashFormRe.MatchString(f.BindingHash) || pkt.DecisionId == "" {
		return "", answerBinding{}, false
	}
	return "", answerBinding{packetHash: f.PacketHash, bindingHash: f.BindingHash, decisionID: string(pkt.DecisionId)}, true
}

// approvalRefusals are the words of each way the core can refuse an answer. None names a code, a person or a check.
var approvalRefusals = map[string]string{
	"NOT_ELIGIBLE":      "Decurrent did not accept this answer. You may not answer this request, or the approval evidence it needs is missing.",
	"ANSWERED_BEFORE":   "This request was answered before. Nothing was changed.",
	"REQUEST_EXPIRED":   "This request expired before it was answered. Nothing was changed.",
	"NOT_WAITING":       "This request is not waiting for an answer. Nothing was changed.",
	"NOT_PERMITTED":     "Your sign-in does not allow this answer. Nothing was changed.",
	"EVIDENCE_REQUIRED": "Approving needs evidence that this console cannot get for you yet. Nothing was changed.",
	"NOT_SET_UP":        "Answering from the console is not set up for this tenant. Nothing was changed.",
}

func (h *handler) sendApprovalResult(w http.ResponseWriter, a coreclient.Answer) {
	if !a.Recorded {
		code, text := a.Code, approvalRefusals[a.Code]
		if text == "" {
			code, text = "NOT_PERMITTED", approvalRefusals["NOT_PERMITTED"]
		}
		h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": "approval.answer", "result": "REFUSED", "text": "Not recorded.", "refused": map[string]any{"code": code, "text": text}}, &contracts.ConsoleActionResultV1{})
		return
	}
	h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "kind": "approval.answer", "result": "APPLIED", "text": "Your answer was recorded. Decurrent checks again before anything is sent.", "refused": nil}, &contracts.ConsoleActionResultV1{})
}
