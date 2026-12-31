package web

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17, AGENT-08, AGENT-13, AGENT-16; the Steward's O9 of docs#485; A2381).
//
//	GET  /console/v1/actions/{ref}/hold  ops: the core's account of one held action and the controls it offers -> console-held-action.v1
//	POST /console/v1/actions/{ref}/hold/start  ops (session, CSRF): the operator's one decision on it, started -> console-held-start.v1 (where to send the browser for a sign-in bound to THAT decision)
//	POST /console/v1/actions/confirm           (the generic confirmation, once the browser is back from the provider) -> console-held-result.v2
//
// The console decides nothing about the action. The core says what is held, why, on what evidence and what may be done; this file turns that into the contract and adds only what the console itself knows:
// the permission of the signed-in person (the enterprise's groups, A2022), and two refusals that hold whatever the core says: a hold whose result is unknown is never overridden or refused (INV-07: nothing
// may be sent while the result is unknown; only a read-only re-check and the operator's own statement of what they saw exist), and no other hold takes a re-check or a recorded outcome. The decision
// carries the version of the hold the person was shown (exact-bound; a changed hold is void, O4) and the person only from the session (INV-12). The decision is taken after a step-up for THAT decision
// (A2305): the console sends the person to the enterprise's identity provider, whose token is bound to the hash of the hold, the version, the decision and the person's words; the token comes back with the
// browser and the generic confirmation sends the decision to the ops process once. An override is a request for an exact-bound approval followed by a fresh Trust decision and a fresh grant, never a bypass
// (O9, INV-03, INV-17); a decision whose answer was not clear is never sent again (AGENT-08). The operator's note is evidence, never a verdict (INV-04). The bound on the length of the reason is the
// enterprise's value and has no default here (AGENT-16).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
)

// The two permissions of the control on a held action: the enterprise's groups carry them (access.Map). Only the ops role holds one.
const (
	PermissionHeldOverride = "held.override"
	PermissionHeldDecide   = "held.decide"
)

// HeldControl is one control the core offers on a hold. Kind is OVERRIDE, REFUSE, RECHECK or RECORD_OUTCOME; DisabledReason is the core's plain words when it is not enabled.
type HeldControl struct {
	Kind           string
	Enabled        bool
	DisabledReason string
}

// HeldEvidence is one masked fact the hold rests on.
type HeldEvidence struct{ Label, Value string }

// HeldFacts is the core's account of one hold. Version is opaque: the core makes it from the action, the hold reason, the evidence and the policy version, and checks it again on a decision.
type HeldFacts struct {
	Ref        string
	Version    string
	State      string // NOT_COMMITTED, NOT_SENT, SENT_RESULT_UNKNOWN, VERIFIED_HAPPENED or VERIFIED_DID_NOT_HAPPEN
	ActionText string
	Target     string // masked; empty when there is none
	HoldReason string // empty when the action is not held
	Advice     string // empty when there is none
	Evidence   []HeldEvidence
	Controls   []HeldControl
}

// HeldSource is where the core's account of a hold is read from. It is tenant-bound by its own login; a missing hold, another tenant's and one the person may not see are one answer: not found.
type HeldSource interface {
	Held(ctx context.Context, ref string) (HeldFacts, time.Time, bool, error)
}

var (
	holdPathRe    = regexp.MustCompile(`\A/console/v1/actions/(inv_[0-9A-Za-z]{2,32})/hold\z`)
	holdStartRe   = regexp.MustCompile(`\A/console/v1/actions/(inv_[0-9A-Za-z]{2,32})/hold/start\z`)
	holdVersionRe = regexp.MustCompile(`\A[A-Za-z0-9_-]{16,128}\z`)
	heldStates    = []string{"NOT_COMMITTED", "NOT_SENT", "SENT_RESULT_UNKNOWN", "VERIFIED_HAPPENED", "VERIFIED_DID_NOT_HAPPEN"}
	heldRefusals  = []string{"NOT_PERMITTED", "NOT_HELD", "STATE_CHANGED", "HOLD_EXPIRED", "NOT_ALLOWED", "ALREADY_DECIDED", "REASON_REFUSED", "UNAVAILABLE"}
)

const (
	noPermissionText  = "Your account does not hold the permission this control needs."
	notOfferedText    = "This control is not available for this action."
	unavailableText   = "Decurrent could not take this decision. Nothing was changed."
	reasonRefusedText = "The reason was not accepted. Say why in your own words, in plain text and within the length the enterprise allows. Nothing was changed."
	maxDecided        = 4096
)

func (h *handler) heldOn() bool { return h.c.Held != nil }

// heldControls is the controls the page draws: the core's, in the core's order, with only the kinds that belong to the state, once each, each enabled only when the core enables it and the person holds its permission.
func heldControls(permissions []string, f HeldFacts) []contracts.ConsoleHeldActionV1ControlsItem {
	kinds := []string{"OVERRIDE", "REFUSE"}
	if f.State == "SENT_RESULT_UNKNOWN" {
		kinds = []string{"RECHECK", "RECORD_OUTCOME"}
	}
	out := []contracts.ConsoleHeldActionV1ControlsItem{}
	seen := map[string]bool{}
	for _, c := range f.Controls {
		if !slices.Contains(kinds, c.Kind) || seen[c.Kind] {
			continue
		}
		seen[c.Kind] = true
		need := PermissionHeldDecide
		if c.Kind == "OVERRIDE" {
			need = PermissionHeldOverride
		}
		item := contracts.ConsoleHeldActionV1ControlsItem{Kind: contracts.ConsoleHeldActionV1ControlsItemKind(c.Kind), Enabled: c.Enabled}
		var why string
		switch {
		case !slices.Contains(permissions, need):
			item.Enabled, why = false, noPermissionText
		case !c.Enabled:
			why = c.DisabledReason
			if !plainText(why) { // the core's words are shown only when they are plain words (AGENT-13)
				why = notOfferedText
			}
		}
		if !item.Enabled {
			w := contracts.ConsoleCommonV1PlainText(why)
			item.DisabledReason = &w
		}
		out = append(out, item)
	}
	return out
}

// heldWordsOK is true when every word of the hold that the page would show is the contract's own kind of text: plain, within its length, with no run of five digits.
func heldWordsOK(f HeldFacts) bool {
	if !plainText(f.ActionText) || !holdVersionRe.MatchString(f.Version) || !slices.Contains(heldStates, f.State) || (f.Target != "" && (utf8.RuneCountInString(f.Target) > 60 || digitRun.MatchString(f.Target))) {
		return false
	}
	for _, s := range []string{f.HoldReason, f.Advice} {
		if s != "" && !plainText(s) {
			return false
		}
	}
	for _, e := range f.Evidence {
		if !validLabel(e.Label) || e.Value == "" || utf8.RuneCountInString(e.Value) > 60 || digitRun.MatchString(e.Value) || !utf8.ValidString(e.Value) {
			return false
		}
	}
	return true
}

func (h *handler) heldOne(w http.ResponseWriter, r *http.Request, ref string) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Ops {
		h.notFound(w)
		return
	}
	f, asOf, found, err := h.c.Held.Held(r.Context(), ref)
	if err != nil {
		h.unavailable(w, "hold")
		return
	}
	if !found || f.Ref != ref {
		h.notFound(w)
		return
	}
	if !heldWordsOK(f) { // a hold with a word that is not plain (a digit run, a control character) is not shown at all: nothing could be verified (AGENT-13)
		h.unavailable(w, "hold words")
		return
	}
	out := contracts.ConsoleHeldActionV1{SchemaVersion: contracts.ConsoleHeldActionV1SchemaVersion10, AsOf: stamp(asOf), ActionRef: contracts.CommonV2InvestigationId(ref), HoldVersion: f.Version,
		ExecutionState: contracts.ConsoleHeldActionV1ExecutionState(f.State), ActionText: contracts.ConsoleCommonV1PlainText(f.ActionText), Evidence: []contracts.ConsoleCommonV1Fact{}, Controls: heldControls(s.Permissions, f)}
	if f.Target != "" {
		t := contracts.ConsoleCommonV1MaskedReference(f.Target)
		out.TargetMasked = &t
	}
	if f.HoldReason != "" {
		t := contracts.ConsoleCommonV1PlainText(f.HoldReason)
		out.HoldReason = &t
	}
	if f.Advice != "" {
		t := contracts.ConsoleCommonV1PlainText(f.Advice)
		out.Advice = &t
	}
	for _, e := range f.Evidence {
		out.Evidence = append(out.Evidence, contracts.ConsoleCommonV1Fact{Label: contracts.ConsoleCommonV1Label(e.Label), ValueMasked: contracts.ConsoleCommonV1MaskedReference(e.Value)})
	}
	h.sendTyped(w, out, &contracts.ConsoleHeldActionV1{})
}

type heldBody struct {
	SchemaVersion string  `json:"schema_version"`
	HoldVersion   string  `json:"hold_version"`
	Decision      string  `json:"decision"`
	Reason        *string `json:"reason"`
	Observed      *string `json:"observed"`
}

// decodeHeld reads exactly console-held-decision.v1: every member present, none unknown, nothing after the document, and the rules the schema states between them.
func decodeHeld(b []byte) (heldBody, bool) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(b, &members); err != nil || len(members) != 5 {
		return heldBody{}, false
	}
	var in heldBody
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return in, false
	}
	for _, k := range []string{"schema_version", "hold_version", "decision", "reason", "observed"} {
		if _, ok := members[k]; !ok {
			return in, false
		}
	}
	if in.SchemaVersion != "1.0" || !holdVersionRe.MatchString(in.HoldVersion) || !slices.Contains([]string{"OVERRIDE", "REFUSE", "RECHECK", "RECORD_OUTCOME"}, in.Decision) {
		return in, false
	}
	if (in.Decision == "RECHECK") != (in.Reason == nil) || (in.Decision == "RECORD_OUTCOME") != (in.Observed != nil) {
		return in, false
	}
	if in.Observed != nil && *in.Observed != "HAPPENED" && *in.Observed != "DID_NOT_HAPPEN" {
		return in, false
	}
	if in.Decision == "RECHECK" && in.Observed != nil {
		return in, false
	}
	return in, true
}

// reasonOK is the operator's own words: not blank, within the enterprise's bound, valid text with no control character. A run of digits is not refused (O9, 31 Dec 2026): the ops store masks the words before they reach the Record or the row, and the token binds the words as typed.
func (h *handler) reasonOK(s string) bool {
	if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > h.c.HeldReasonMax {
		return false
	}
	return !strings.ContainsFunc(s, unicode.IsControl)
}

// heldRefusalText is the console's own words for each way a decision can be refused, by code. The core's reasons are never shown: only a code of the closed set and these words.
var heldRefusalText = map[string]string{
	"NOT_PERMITTED":         noPermissionText,
	"NOT_HELD":              "This action is not held now. Nothing was changed.",
	"STATE_CHANGED":         "The hold changed after you opened it, so the decision was not accepted. Open it again to see the current state.",
	"HOLD_EXPIRED":          "The hold ran out before your decision arrived. Nothing was changed.",
	"NOT_ALLOWED":           "This decision is not open on this action. Nothing was changed.",
	"ALREADY_DECIDED":       "A decision on this action was already recorded. Nothing was changed.",
	"REASON_REFUSED":        reasonRefusedText,
	"STEP_UP_REQUIRED":      "Your sign-in was not strong enough for this decision. Sign in again, then try again. Nothing was changed.",
	"TOKEN_REPLAYED":        "That sign-in was already used. Nothing was changed. Try again.",
	"TOKEN_NOT_FOR_REQUEST": "That sign-in is for another decision. Nothing was changed. Try again.",
	"UNAVAILABLE":           unavailableText,
}

// heldRecordedText is what a recorded decision says. It claims only what the core did: it recorded the decision. An override sent nothing and a fresh Trust decision must follow (INV-03, INV-17); a recorded
// outcome is the operator's own statement, never Decurrent's proof (INV-04).
var heldRecordedText = map[string]string{
	"OVERRIDE":       "Your override is recorded. Decurrent must decide again before anything is sent; this sent nothing.",
	"REFUSE":         "Your refusal is recorded. Nothing was sent by this.",
	"RECHECK":        "Your re-check is recorded. Nothing was sent by this.",
	"RECORD_OUTCOME": "Your note is recorded as what you saw. It is your statement, not Decurrent's proof.",
}

// sendHeldResult answers the confirmation of a decision with console-held-result.v2: recorded, or refused with a code of the closed set and the console's words for it.
func (h *handler) sendHeldResult(w http.ResponseWriter, a opsclient.HeldAnswer) {
	res := map[string]any{"schema_version": "1.0", "result": "REFUSED", "code": nil, "text": ""}
	if a.Decided {
		text, known := heldRecordedText[a.Decision]
		if !known {
			text = "Your decision is recorded."
		}
		res["result"], res["text"] = "RECORDED", text
	} else {
		code := a.RefusedCode
		text, known := heldRefusalText[code]
		if !known || code == "" {
			code, text = "UNAVAILABLE", unavailableText
		}
		res["code"], res["text"] = code, text
	}
	h.send(w, http.StatusOK, res, &contracts.ConsoleHeldResultV2{})
}

// heldStartResult answers the start of a decision with console-held-start.v1: where to send the browser, or a refusal in the console's words before any sign-in is asked for.
func (h *handler) heldStartResult(w http.ResponseWriter, redirect string, fresh bool, code string) {
	res := map[string]any{"schema_version": "1.0", "result": "REDIRECT", "redirect_to": redirect, "fresh_login": fresh, "refused": nil}
	if code != "" {
		res = map[string]any{"schema_version": "1.0", "result": "REFUSED", "redirect_to": nil, "fresh_login": false, "refused": map[string]any{"code": code, "text": heldRefusalText[code]}}
	}
	h.send(w, http.StatusOK, res, &contracts.ConsoleHeldStartV1{})
}

func (h *handler) heldStart(w http.ResponseWriter, r *http.Request, ref string) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Ops {
		h.notFound(w)
		return
	}
	raw, ok := h.write(w, r, s)
	if !ok {
		return
	}
	in, ok := decodeHeld(raw)
	if !ok {
		h.notFound(w)
		return
	}
	need, kind := PermissionHeldDecide, operatoraction.HeldDecide
	if in.Decision == "OVERRIDE" {
		need, kind = PermissionHeldOverride, operatoraction.HeldOverride
	}
	if !slices.Contains(s.Permissions, need) {
		h.heldStartResult(w, "", false, "NOT_PERMITTED")
		return
	}
	reason := ""
	if in.Reason != nil {
		if !h.reasonOK(*in.Reason) {
			h.heldStartResult(w, "", false, "REASON_REFUSED")
			return
		}
		reason = *in.Reason
	}
	f, _, found, err := h.c.Held.Held(r.Context(), ref)
	if err != nil {
		h.unavailable(w, "hold")
		return
	}
	if !found || f.Ref != ref || f.HoldReason == "" {
		h.heldStartResult(w, "", false, "NOT_HELD")
		return
	}
	if f.Version != in.HoldVersion {
		h.heldStartResult(w, "", false, "STATE_CHANGED")
		return
	}
	offered := false
	for _, c := range heldControls(s.Permissions, f) {
		offered = offered || (string(c.Kind) == in.Decision && c.Enabled)
	}
	if !offered {
		h.heldStartResult(w, "", false, "NOT_ALLOWED")
		return
	}
	observed := ""
	if in.Observed != nil {
		observed = *in.Observed
	}
	st, err := h.c.Actions.Start(r.Context(), s.Subject, token, actions.Start{Kind: kind, Held: &actions.HeldDecision{Ref: ref, Version: in.HoldVersion, Decision: in.Decision, Reason: reason, Observed: observed}})
	if err != nil || st.RefusedCode != "" || st.RedirectTo == "" {
		h.c.Log.Info("a held-action decision could not be started")
		h.heldStartResult(w, "", false, "UNAVAILABLE")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: actionCookieName, Value: st.CookieValue, Path: "/", MaxAge: h.cookie.loginMaxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	h.heldStartResult(w, st.RedirectTo, st.Fresh, "")
}

// heldPermitted is true for an operator who holds a permission of the control on a held action: such a person may finish a decision they started even if they hold no other action.
func heldPermitted(role access.Role, permissions []string) bool {
	return role == access.Ops && (slices.Contains(permissions, PermissionHeldOverride) || slices.Contains(permissions, PermissionHeldDecide))
}

var errHeldConfig = errors.New("web: the held source, the held-reason bound, the actions and the actions screen are all given or none (the bound has no default)")

func heldConfigOK(c Config) error {
	wired := []bool{c.Held != nil, c.HeldReasonMax > 0}
	if c.HeldReasonMax < 0 || (slices.Contains(wired, true) && (slices.Contains(wired, false) || c.ActionItems == nil || c.Actions == nil)) {
		return errHeldConfig
	}
	return nil
}
