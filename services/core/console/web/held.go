package web

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17, AGENT-08, AGENT-13, AGENT-16; the Steward's O9 of docs#485; A2381).
//
//	GET  /console/v1/actions/{ref}/hold  ops: the core's account of one held action and the controls it offers -> console-held-action.v1
//	POST /console/v1/actions/{ref}/hold  ops (session, CSRF): the operator's one decision on it -> console-held-result.v1
//
// The console decides nothing about the action. The core says what is held, why, on what evidence and what may be done; this file turns that into the contract and adds only what the console itself knows:
// the permission of the signed-in person (the enterprise's groups, A2022), and two refusals that hold whatever the core says: a hold whose result is unknown is never overridden or refused (INV-07: nothing
// may be sent while the result is unknown; only a read-only re-check and the operator's own statement of what they saw exist), and no other hold takes a re-check or a recorded outcome. The decision
// carries the version of the hold the person was shown (exact-bound; a changed hold is void, O4) and the person only from the session (INV-12). It is sent to the core once: an override is a request for an
// exact-bound approval followed by a fresh Trust decision and a fresh grant, never a bypass (O9, INV-03, INV-17); a decision whose answer was not clear is never sent again (AGENT-08). The
// operator's note is evidence, never a verdict (INV-04). The bound on the length of the reason is the enterprise's value and has no default here (AGENT-16).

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
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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

// HeldDecision is what the console sends the core: the person from the verified session, the action, the version shown, the kind and the person's own words.
type HeldDecision struct {
	Subject  string
	Ref      string
	Version  string
	Kind     string
	Reason   string // empty for a re-check
	Observed string // HAPPENED or DID_NOT_HAPPEN, for a recorded outcome only
}

// HeldAnswer is the core's clear answer to a decision. Recorded is true only when the core recorded it.
type HeldAnswer struct {
	Recorded bool
	Code     string
	Text     string
}

// HeldDecider sends one decision to the core, once. An error means the answer was not clear; the console never sends the decision again.
type HeldDecider interface {
	Decide(ctx context.Context, d HeldDecision) (HeldAnswer, error)
}

var (
	holdPathRe    = regexp.MustCompile(`\A/console/v1/actions/(inv_[0-9A-Za-z]{2,32})/hold\z`)
	holdVersionRe = regexp.MustCompile(`\A[A-Za-z0-9_-]{16,128}\z`)
	heldStates    = []string{"NOT_COMMITTED", "NOT_SENT", "SENT_RESULT_UNKNOWN", "VERIFIED_HAPPENED", "VERIFIED_DID_NOT_HAPPEN"}
	heldRefusals  = []string{"NOT_PERMITTED", "NOT_HELD", "STATE_CHANGED", "HOLD_EXPIRED", "NOT_ALLOWED", "ALREADY_DECIDED", "REASON_REFUSED", "UNAVAILABLE"}
)

const (
	noPermissionText  = "Your account does not hold the permission this control needs."
	notOfferedText    = "This control is not available for this action."
	unavailableText   = "Decurrent could not take this decision. Nothing was changed."
	reasonRefusedText = "Say why in your own words, in plain text and within the length the enterprise allows."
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

func (h *handler) heldResult(w http.ResponseWriter, recorded bool, code, text string) {
	res := map[string]any{"schema_version": "1.0", "result": "REFUSED", "code": code, "text": text}
	if recorded {
		res["result"], res["code"] = "RECORDED", nil
	}
	h.send(w, http.StatusOK, res, &contracts.ConsoleHeldResultV1{})
}

func (h *handler) heldDecide(w http.ResponseWriter, r *http.Request, ref string) {
	s, _, ok := h.current(w, r)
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
	need := PermissionHeldDecide
	if in.Decision == "OVERRIDE" {
		need = PermissionHeldOverride
	}
	if !slices.Contains(s.Permissions, need) {
		h.heldResult(w, false, "NOT_PERMITTED", noPermissionText)
		return
	}
	reason := ""
	if in.Reason != nil {
		if !h.reasonOK(*in.Reason) {
			h.heldResult(w, false, "REASON_REFUSED", reasonRefusedText)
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
		h.heldResult(w, false, "NOT_HELD", "This action is not held now.")
		return
	}
	if f.Version != in.HoldVersion {
		h.heldResult(w, false, "STATE_CHANGED", "The hold changed after you opened it, so the decision was not accepted. Open it again to see the current state.")
		return
	}
	var offered *contracts.ConsoleHeldActionV1ControlsItem
	for _, c := range heldControls(s.Permissions, f) {
		if string(c.Kind) == in.Decision {
			offered = &c
			break
		}
	}
	if offered == nil || !offered.Enabled {
		text := notOfferedText
		if offered != nil && offered.DisabledReason != nil {
			text = string(*offered.DisabledReason)
		}
		h.heldResult(w, false, "NOT_ALLOWED", text)
		return
	}
	key := ref + "/" + in.HoldVersion
	if !h.heldClaim(key + "/" + in.Decision) {
		h.heldResult(w, false, "ALREADY_DECIDED", "A decision on this action is already being taken or was taken.")
		return
	}
	observed := ""
	if in.Observed != nil {
		observed = *in.Observed
	}
	ans, err := h.c.HeldDecider.Decide(r.Context(), HeldDecision{Subject: s.Subject, Ref: ref, Version: in.HoldVersion, Kind: in.Decision, Reason: reason, Observed: observed})
	if err != nil {
		h.heldRelease(key+"/"+in.Decision, false)
		h.c.Log.Warn("a held-action decision had no clear answer", "decision", in.Decision)
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "We could not confirm the result. Look at the current state before you try again.", false)
		return
	}
	h.heldRelease(key+"/"+in.Decision, ans.Recorded)
	code, text := ans.Code, ans.Text
	if !ans.Recorded && (!slices.Contains(heldRefusals, code) || code == "") {
		code, text = "UNAVAILABLE", unavailableText
	}
	if !plainText(text) {
		text = unavailableText
	}
	h.heldResult(w, ans.Recorded, code, text)
}

// heldClaim takes the one place for a decision on one hold; it is refused when the same decision is in flight or was recorded. The core enforces the same once-only on its own exact-bound approval.
func (h *handler) heldClaim(key string) bool {
	h.heldMu.Lock()
	defer h.heldMu.Unlock()
	if h.heldBusy == nil {
		h.heldBusy, h.heldDone = map[string]bool{}, map[string]bool{}
	}
	if h.heldBusy[key] || h.heldDone[key] {
		return false
	}
	h.heldBusy[key] = true
	return true
}

func (h *handler) heldRelease(key string, recorded bool) {
	h.heldMu.Lock()
	defer h.heldMu.Unlock()
	delete(h.heldBusy, key)
	if recorded {
		if len(h.heldDone) >= maxDecided {
			h.heldDone = map[string]bool{}
		}
		h.heldDone[key] = true
	}
}

var errHeldConfig = errors.New("web: the held source, its decider, the held-reason bound and the actions screen are all given or none (the bound has no default)")

func heldConfigOK(c Config) error {
	wired := []bool{c.Held != nil, c.HeldDecider != nil, c.HeldReasonMax > 0}
	if slices.Contains(wired, true) && (slices.Contains(wired, false) || c.ActionItems == nil) {
		return errHeldConfig
	}
	if c.HeldReasonMax < 0 {
		return errHeldConfig
	}
	return nil
}
