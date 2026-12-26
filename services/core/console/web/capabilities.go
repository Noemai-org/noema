package web

// The capabilities screen and the preview of a mode change (UI-08 slice 2; REQ-UI-003, REQ-TRU-017; INV-12, AGENT-13; A2025, A1903, A1905; design note 7.2 and 8).
//
// What the screen shows is two readings and nothing the page works out: the facts of each capability, from the ops process that decides a mode change with the same code (the setting in force, the
// mode it gives after the caps, every cap that holds it down, the evidence rule, the connector), and the earlier versions of each setting, from the database through the console's read-only login.
// The preview is the ops process's own dry run of the change, with the work the change would touch counted from the database. Words come from this file only; the core's own sentences are never
// shown and a code is never shown as a code. A value that was not read is not shown: when either side does not answer the screen says so (503) and shows nothing.

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

var previewPath = regexp.MustCompile(`\A/console/v1/capabilities/([a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)/preview\z`)

func (h *handler) writeSide() bool { return h.c.Actions != nil }

var modeOrder = []string{"OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"}

func rank(m string) int {
	for i, v := range modeOrder {
		if v == m {
			return i
		}
	}
	return 0
}

// refusalWords is what each code of a refusal says to a person. None names a code, a tenant, a person or a value.
var refusalWords = map[string]string{
	"NOT_PERMITTED":              "Your sign-in does not allow this.",
	"CROSS_TENANT":               "This sign-in was for another tenant. Nothing was changed.",
	"STEP_UP_REQUIRED":           "This needs a fresh sign-in. Sign in again and try once more.",
	"STALE_VERSION":              "The setting changed since you opened it. Check again, then decide again.",
	"KILL_SWITCH_ON":             "The kill switch is on, so a mode cannot be raised. A person must release it first.",
	"GOVERNED_EVIDENCE_REQUIRED": "GOVERNED needs the committed evidence record for this capability, and it is not there.",
	"TOKEN_REPLAYED":             "This sign-in was already used. Nothing was changed.",
	"TOKEN_NOT_FOR_REQUEST":      "This sign-in was for a different change. Nothing was changed.",
	"UNCHANGED":                  "That is the setting already in force. Nothing changes.",
	"INVALID_CONFIG":             "That setting is not allowed.",
	"SEGMENT_UNSUPPORTED":        "A setting for one part of a capability is not supported yet.",
	"UNAVAILABLE":                "We could not reach Noema's control service. Nothing was changed.",
	"NOT_WAITING":                approvalRefusalsText("NOT_WAITING"),
	"REQUEST_EXPIRED":            approvalRefusalsText("REQUEST_EXPIRED"),
	"NOT_SET_UP":                 approvalRefusalsText("NOT_SET_UP"),
}

func refusalText(code string) string {
	if t, ok := refusalWords[code]; ok {
		return t
	}
	return refusalWords["NOT_PERMITTED"]
}

var digitRuns = regexp.MustCompile(`[0-9]{5}`)

// plain is a text that is safe for the page: 1 to 200 characters and no run of five digits (AGENT-13). Anything else is the fallback.
func plain(s, fallback string) string {
	if s == "" || utf8.RuneCountInString(s) > 200 || digitRuns.MatchString(s) || !utf8.ValidString(s) {
		return fallback
	}
	return s
}

// label is a short label (1 to 80 characters, no run of five digits) from the pack's own words: the first sentence, cut at 80 characters, or the capability's own name made readable.
func label(pack, capability string) string {
	t := strings.TrimSpace(pack)
	if i := strings.IndexAny(t, ".\n"); i > 0 {
		t = strings.TrimSpace(t[:i])
	}
	if utf8.RuneCountInString(t) > 80 {
		t = string([]rune(t)[:80])
	}
	if validLabel(t) {
		return t
	}
	return strings.NewReplacer(".", " ", "_", " ").Replace(capability)
}

// operatorLabel says who changed a setting as the console says it: "You" for the signed-in person, otherwise a masked reference. The Record keeps the subject; the page never receives it.
func operatorLabel(changedBy string, s session.Session) string {
	name := strings.TrimPrefix(changedBy, "operator:")
	if name == changedBy || name == "" {
		return "An operator"
	}
	if name == s.Subject {
		return "You"
	}
	r := []rune(name)
	if len(r) > 4 {
		r = r[len(r)-4:]
	}
	return "Operator ••••" + string(r)
}

func modeOf(read bool, write string) string {
	switch {
	case write == "OFF" && !read:
		return "OFF"
	case write == "OFF":
		return "READ"
	}
	return write
}

func tsOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func stamps(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// limits lists every source that holds the highest mode down, the highest mode allowed, and the words. A cap is never silent.
func limits(f opsview.Facts) (highest string, by []map[string]any) {
	highest = "GOVERNED"
	cap := func(src, mode string) {
		if rank(mode) < rank("GOVERNED") {
			by = append(by, map[string]any{"source": src, "text": map[string]string{"PACK": "The pack allows at most ", "TIER": "The connector's qualification allows at most ", "POLICY": "Trust policy allows at most "}[src] + mode + "."})
			if rank(mode) < rank(highest) {
				highest = mode
			}
		}
	}
	cap("PACK", f.CapPack)
	cap("TIER", f.CapTier)
	cap("POLICY", f.CapPolicy)
	if !f.Synthetic && !f.EvidenceMet && rank(highest) >= rank("GOVERNED") {
		by = append(by, map[string]any{"source": "EVIDENCE", "text": "GOVERNED needs the committed evidence record for this capability, and it is not there."})
		highest = "ASSISTED"
	}
	if !f.Synthetic && !f.RealStanding && rank(highest) > rank("SHADOW") {
		by = append(by, map[string]any{"source": "POLICY", "text": "A real tenant needs an approver's standing source before ASSISTED or GOVERNED, and none is in place."})
		highest = "SHADOW"
	}
	if f.KillSwitchOn {
		by = append(by, map[string]any{"source": "KILL_SWITCH", "text": "The kill switch is on, so no mode can be raised."})
	}
	if by == nil {
		by = []map[string]any{}
	}
	return highest, by
}

func (h *handler) unavailable(w http.ResponseWriter, why string) {
	h.c.Log.Warn("a screen could not be read", "reason", why)
	h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "This is unavailable right now.", true)
}

// send writes a contract answer: the members are checked against the generated type (closed, required, no null where none is allowed) before a byte leaves, so a page never gets a shape no one defined.
func (h *handler) send(w http.ResponseWriter, status int, body map[string]any, into any) {
	b, err := json.Marshal(body)
	if err != nil || json.Unmarshal(b, into) != nil {
		h.c.Log.Error("an answer did not fit its contract", "reason", "contract")
		h.problem(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "This is unavailable right now.", false)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// roleMay is the one uniform answer for a role a route does not list: the one 404 of design note 7.3.
func (h *handler) notFound(w http.ResponseWriter) {
	h.problem(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "This is unavailable.", false)
}

func (h *handler) capabilities(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Ops && s.Role != access.Audit {
		h.notFound(w)
		return
	}
	facts, err := h.c.Ops.Facts(r.Context())
	if err != nil {
		h.unavailable(w, "facts")
		return
	}
	versions, err := h.c.Settings.Settings(r.Context(), h.c.HistoryPerCapability)
	if err != nil {
		h.unavailable(w, "settings")
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil || !validLabel(sh.TenantName) {
		h.unavailable(w, "shell")
		return
	}
	earlier := map[string][]read.Version{}
	for _, v := range versions {
		earlier[v.Capability] = append(earlier[v.Capability], v)
	}
	items := make([]map[string]any, 0, len(facts.Capabilities))
	for _, f := range facts.Capabilities {
		highest, by := limits(f)
		evidence := map[string]any{"status": "NOT_NEEDED", "text": "A synthetic tenant needs no evidence record."}
		switch {
		case f.Synthetic:
		case f.EvidenceMet:
			evidence = map[string]any{"status": "COMMITTED", "text": "The committed evidence record is in place."}
		default:
			evidence = map[string]any{"status": "MISSING", "text": "No committed evidence record, so GOVERNED is not allowed."}
		}
		conn := map[string]any{"connector_label": nil, "qualification": "MISSING", "valid_until": nil}
		if f.ConnectorKnown && f.ConnectorID != "" {
			if validLabel(f.ConnectorID) {
				conn["connector_label"] = f.ConnectorID
			}
			switch {
			case f.ConnectorFound && !f.ConnectorExpiry:
				conn["qualification"] = "QUALIFIED"
			case f.ConnectorFound:
				conn["qualification"] = "EXPIRED"
			}
			conn["valid_until"] = tsOrNil(f.ConnectorUntil)
		}
		setting := map[string]any{"config_version": f.SettingVersion, "mode": f.SettingMode, "not_before": tsOrNil(f.NotBefore), "not_after": tsOrNil(f.NotAfter), "changed_at": tsOrNil(f.ChangedAt), "changed_by": nil}
		if f.ChangedBy != "" {
			setting["changed_by"] = operatorLabel(f.ChangedBy, s)
		}
		history := []map[string]any{}
		for _, v := range earlier[f.CapabilityID] {
			if v.Version >= f.SettingVersion { // the version in force is the setting, not its history
				continue
			}
			history = append(history, map[string]any{"config_version": v.Version, "mode": modeOf(v.ReadEnabled, v.WriteMode), "changed_at": stamps(&v.ChangedAt), "changed_by": operatorLabel(v.ChangedBy, s)})
		}
		items = append(items, map[string]any{
			"capability_id": f.CapabilityID, "label": label(f.Label, f.CapabilityID), "setting": setting, "effective_mode": f.Effective,
			"highest_allowed": map[string]any{"mode": highest, "limited_by": by}, "evidence": evidence, "connector": conn, "history": history,
		})
	}
	var since *contracts.CommonV2Timestamp
	if sh.KillSwitchOn && sh.KillSince != nil {
		ts := stamp(*sh.KillSince)
		since = &ts
	}
	ks := map[string]any{"on": sh.KillSwitchOn, "since": nil, "scoped_brakes": sh.ScopedBrakes}
	if since != nil {
		ks["since"] = string(*since)
	}
	now := stamp(h.c.Clock.Now())
	h.send(w, http.StatusOK, map[string]any{"schema_version": "1.0", "as_of": string(now), "list_version": listVersion(items), "kill_switch": ks, "items": items}, &contracts.ConsoleCapabilitiesV1{})
}

// listVersion is an opaque version of the list: a short digest of what it shows, so a page can tell a missed update from a quiet list.
func listVersion(items []map[string]any) string {
	b, _ := json.Marshal(items)
	var sum uint64 = 14695981039346656037
	for _, c := range b {
		sum = (sum ^ uint64(c)) * 1099511628211
	}
	const letters = "abcdefghijklmnop" // sixteen letters: a version names no digit, so it can never be read as a number
	out := make([]byte, 16)
	for i := 15; i >= 0; i-- {
		out[i], sum = letters[sum&15], sum>>4
	}
	return string(out)
}

func (h *handler) preview(w http.ResponseWriter, r *http.Request, capability string) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	modes := q["mode"]
	if s.Role != access.Ops || len(q) != 1 || len(modes) != 1 {
		h.notFound(w)
		return
	}
	req, ok := modeChangeRequest(capability, modes[0], 0)
	if !ok {
		h.notFound(w)
		return
	}
	p, err := h.c.Ops.Preview(r.Context(), req)
	if err != nil {
		h.unavailable(w, "preview")
		return
	}
	pend, err := h.c.Settings.Pending(r.Context(), capability)
	if err != nil {
		h.unavailable(w, "pending")
		return
	}
	change := p.Change
	var refusal any
	if p.Refusal != nil {
		code := p.Refusal.Code
		refusal = map[string]any{"code": code, "text": refusalText(code)}
		if change == "" {
			change = "SIDEWAYS"
			if code == "UNCHANGED" {
				change = "UNCHANGED"
			}
		}
	}
	text := "Work already waiting is not changed by a raise."
	switch {
	case p.Refusal != nil:
		text = "Nothing changes: the change is refused."
	case change == "LOWER" || change == "SIDEWAYS":
		text = "Work already waiting for this capability will no longer be acted on at the old mode. Nothing is sent that the new mode does not allow."
	}
	h.send(w, http.StatusOK, map[string]any{
		"schema_version": "1.0", "as_of": string(stamp(h.c.Clock.Now())), "capability_id": capability, "config_version_seen": p.Seen,
		"before": map[string]any{"mode": p.Before, "effective_mode": p.BeforeEffective},
		"after":  map[string]any{"mode": p.After, "effective_mode": p.AfterEffective, "capped_by": nonNil(p.CappedBy)},
		"change": change, "fresh_login_required": p.FreshLoginRequired,
		"pending_work": map[string]any{"approvals_waiting": pend.Approvals, "grants_unspent": pend.Grants, "text": text},
		"refusal":      refusal,
	}, &contracts.ConsoleModePreviewV1{})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// modeChangeRequest is the mode-change-request.v1 of a mode word (the console's own copy of the word-to-members table; the ops process reads the request again with its own decoder).
func modeChangeRequest(capability, mode string, expected int64) (contracts.ModeChangeRequestV1, bool) {
	r := contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: contracts.CommonV2PackId(capability), ExpectedVersion: expected}
	switch mode {
	case "OFF":
		r.ReadEnabled, r.WriteMode = false, "OFF"
	case "READ":
		r.ReadEnabled, r.WriteMode = true, "OFF"
	case "SHADOW", "ASSISTED", "GOVERNED":
		r.ReadEnabled, r.WriteMode = true, contracts.ModeConfigV1WriteMode(mode)
	default:
		return contracts.ModeChangeRequestV1{}, false
	}
	return r, true
}

func approvalRefusalsText(code string) string { return approvalRefusals[code] }
