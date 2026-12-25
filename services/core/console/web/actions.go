package web

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; INV-03, INV-12, INV-16, AGENT-13, AGENT-21; A1891, A1905, A2021, A2024, A2043; design note 6.3 and 11.3): the console starts a write and does not
// make it. The page asks to open one handoff; the console asks the person's identity provider, silently, for a token that names that one handoff and its hash; the provider returns the browser to the
// console's own page, which sends the state and the code back; the console completes the request, checks that the person the provider verified is the person of this session, and forwards the person's own
// token to the control plane, which verifies it against this tenant and this handoff, spends its once-only id in the transaction that opens the handoff, and takes the person from the token. The console
// holds no key, signs nothing, keeps the token only for the one call, and never puts it in an answer, a header, a cookie or a log.
//
// The pending action is bound to the session that began it and spent by the first completion, right or wrong, so a replayed callback, a callback of another session and a guessed state all get the
// one answer of an unknown route. A refusal of the control plane is one closed code and one plain sentence of this file's own; none of the control plane's words reach the page.

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/forward"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// refusals are the plain words of each closed code. They name no tenant, person, check or code of the control plane.
var refusals = map[contracts.ConsoleActionResultV1RefusalCode]string{
	contracts.ConsoleActionResultV1RefusalCodeNOTPERMITTED:     "You may not open handoffs.",
	contracts.ConsoleActionResultV1RefusalCodeSIGNINUSED:       "That sign-in was already used. Try again.",
	contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED:      "Your sign-in for this action has ended. Sign in again, then try again.",
	contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS: "That sign-in is for another person or another action. Nothing was changed. Try again.",
	contracts.ConsoleActionResultV1RefusalCodeINSHADOW:         "This handoff was made in SHADOW. Nothing was handed off, so there is nothing to open.",
	contracts.ConsoleActionResultV1RefusalCodeNOTOPENABLE:      "This handoff cannot be opened: it was decided in no mode in which a matter is handed off.",
	contracts.ConsoleActionResultV1RefusalCodeNOTAVAILABLE:     "This is unavailable.",
	contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN:         "This could not be completed. Nothing was changed. Try again.",
}

var byReason = map[forward.Reason]contracts.ConsoleActionResultV1RefusalCode{
	forward.NotPermitted:    contracts.ConsoleActionResultV1RefusalCodeNOTPERMITTED,
	forward.TokenUsed:       contracts.ConsoleActionResultV1RefusalCodeSIGNINUSED,
	forward.TokenNotForThis: contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS,
	forward.TokenInvalid:    contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED,
	forward.InShadow:        contracts.ConsoleActionResultV1RefusalCodeINSHADOW,
	forward.NotOpenable:     contracts.ConsoleActionResultV1RefusalCodeNOTOPENABLE,
	forward.NotFound:        contracts.ConsoleActionResultV1RefusalCodeNOTAVAILABLE,
	forward.Unavailable:     contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN,
}

// sessionKey is what a pending action is bound to: the hash of the session's cookie value, never the value.
func sessionKey(cookieValue string) string {
	sum := sha256.Sum256([]byte(cookieValue))
	return hex.EncodeToString(sum[:])
}

// decodeStrict reads one JSON object into a contract: no unknown member, no duplicate key, no second document, no trailing text. The contract's own shape check does the rest.
func decodeStrict(body []byte, into any) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for dec.More() {
		k, err := dec.Token()
		key, isString := k.(string)
		if err != nil || !isString || seen[key] {
			return false
		}
		seen[key] = true
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return false
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return false
	}
	return json.Unmarshal(body, into) == nil
}

func (h *handler) actionStart(w http.ResponseWriter, r *http.Request) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasAction(s.Role, contracts.ConsoleCommonV1ActionKindHandoffOpen) {
		h.notFound(w)
		return
	}
	body, ok := h.write(w, r, s)
	if !ok {
		return
	}
	var req contracts.ConsoleActionStartV1
	if !decodeStrict(body, &req) || req.SchemaVersion != contracts.ConsoleActionStartV1SchemaVersion10 || req.Kind != contracts.ConsoleActionStartV1KindHandoffOpen || !handoffRefRe.MatchString(req.HandoffRef) {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	hash, err := actions.OpenHash(h.c.TenantID, req.HandoffRef)
	if err != nil {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	details, err := json.Marshal([]map[string]string{{"type": "operator_action", "action": actions.KindHandoffOpen, "handoff_ref": req.HandoffRef, "tenant_id": h.c.TenantID, "action_hash": hash}})
	if err != nil {
		h.unavailable(w)
		return
	}
	state, redirect, err := h.c.ActionLogin.BeginAction(string(details))
	if err != nil {
		h.c.Log.Warn("an action could not begin", "reason", "begin")
		h.unavailable(w)
		return
	}
	if err := h.c.Actions.Add(state, actions.Pending{Session: sessionKey(token), Kind: actions.KindHandoffOpen, HandoffRef: req.HandoffRef}); err != nil {
		h.c.Log.Warn("an action could not be kept", "reason", "keep")
		h.unavailable(w)
		return
	}
	h.json(w, contracts.ConsoleActionBeginV1{SchemaVersion: contracts.ConsoleActionBeginV1SchemaVersion10, AuthorizeUrl: redirect})
}

func (h *handler) refusedResult(w http.ResponseWriter, ref string, code contracts.ConsoleActionResultV1RefusalCode) {
	h.json(w, contracts.ConsoleActionResultV1{
		SchemaVersion: contracts.ConsoleActionResultV1SchemaVersion10, Kind: contracts.ConsoleActionResultV1KindHandoffOpen, HandoffRef: ref, Result: contracts.ConsoleActionResultV1ResultREFUSED,
		Refusal: &contracts.ConsoleActionResultV1Refusal{Code: code, Text: contracts.ConsoleCommonV1PlainText(refusals[code])},
	})
}

func (h *handler) actionComplete(w http.ResponseWriter, r *http.Request) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasAction(s.Role, contracts.ConsoleCommonV1ActionKindHandoffOpen) {
		h.notFound(w)
		return
	}
	body, ok := h.write(w, r, s)
	if !ok {
		return
	}
	var req contracts.ConsoleActionCompleteV1
	if !decodeStrict(body, &req) || req.SchemaVersion != contracts.ConsoleActionCompleteV1SchemaVersion10 || req.State == "" {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	// The pending action is spent here, before anything else: a replayed callback, a guessed state, an ended one and one of another session are the same answer as an unknown route.
	p, found := h.c.Actions.Take(req.State)
	if !found || subtle.ConstantTimeCompare([]byte(p.Session), []byte(sessionKey(token))) != 1 {
		h.notFound(w)
		return
	}
	id, bearer, err := h.c.ActionLogin.CompleteAction(r.Context(), req.State, req.Code)
	if err != nil {
		reason := oidc.Reason(err)
		h.c.Log.Info("an action was not completed", "reason", reason)
		code := contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN
		if reason == oidc.ReasonState || reason == oidc.ReasonExpired || reason == oidc.ReasonLogin {
			code = contracts.ConsoleActionResultV1RefusalCodeSIGNINENDED
		}
		h.refusedResult(w, p.HandoffRef, code)
		return
	}
	// The token is the person's own: the person the provider just verified must be the person of this session, or nothing is forwarded.
	if subtle.ConstantTimeCompare([]byte(id.Subject), []byte(s.Subject)) != 1 {
		h.c.Log.Info("an action was not completed", "reason", "person")
		h.refusedResult(w, p.HandoffRef, contracts.ConsoleActionResultV1RefusalCodeSIGNINNOTFORTHIS)
		return
	}
	o, err := h.c.Ops.OpenHandoff(r.Context(), h.c.TenantID, p.HandoffRef, bearer)
	if err != nil {
		var ref *forward.Refused
		code := contracts.ConsoleActionResultV1RefusalCodeTRYAGAIN
		if errors.As(err, &ref) {
			if c, known := byReason[ref.Reason]; known {
				code = c
			}
			h.c.Log.Info("the control plane did not open the handoff", "reason", string(ref.Reason))
		}
		h.refusedResult(w, p.HandoffRef, code)
		return
	}
	res := contracts.ConsoleActionResultV1ResultOPENED
	if !o.First {
		res = contracts.ConsoleActionResultV1ResultALREADYOPENED
	}
	h.json(w, contracts.ConsoleActionResultV1{
		SchemaVersion: contracts.ConsoleActionResultV1SchemaVersion10, Kind: contracts.ConsoleActionResultV1KindHandoffOpen, HandoffRef: o.HandoffRef, Result: res,
		Opened: &contracts.ConsoleActionResultV1Opened{At: stamp(o.OpenedAt), By: contracts.ConsoleCommonV1OperatorLabel(operatorLabel(o.OpenedBy, s.Subject))},
	})
}
