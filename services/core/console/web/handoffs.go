package web

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-004, REQ-TRU-010; INV-04, INV-12, AGENT-13, AGENT-21; A1875, A1906 Q3 to Q10, A2043 to A2050): the handoff list and the number waiting. The handoffs are the handoff
// builder's (EXE-18): this file turns what console/read gives into console-handoff-list.v1 and decides nothing about a handoff. A handoff is `Waiting to be opened` or `Opened` with its age and its reason in
// the pack's words; its target is shown only when the decision says it confirmed it, masked, and is `not confirmed` otherwise, with no candidate; no code, subject or channel reaches the page.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
)

var (
	handoffRefRe  = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
	investigation = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	cursorRe      = regexp.MustCompile(`\Ah1:[1-9][0-9]{0,17}\z`)
	maskedRe      = regexp.MustCompile(`\A[*]{1,8}[A-Za-z0-9]{0,4}\z`)
)

const (
	maxCursor    = 256
	notConfirmed = "not confirmed"
	targetOK     = "Target confirmed"
	wordsWaiting = "Waiting to be opened"
	wordsOpened  = "Opened"
	wordsShadow  = "Would have handed off. Nothing was sent."
	wordsClosed  = "Closed by the system, not opened" // not "Handed over and confirmed": that needs a recorded delivery verification, and no handoff record carries one (A2138 item 5)
	wordsNotMade = "Nothing was handed off in this mode"
	lessThanAMin = "less than a minute"
)

func hasScreen(r access.Role, want contracts.ConsoleCommonV1Screen) bool {
	return slices.Contains(r.Screens(), want)
}

func hasAction(r access.Role, want contracts.ConsoleCommonV1ActionKind) bool {
	return slices.Contains(r.Actions(), want)
}

// waiting is the number every page shows: how many handoffs wait to be opened, from the same count the list reads (A2050). It is nil, never zero, for a role that has no handoffs screen and when
// the count could not be read; the shell still loads.
func (h *handler) waiting(ctx context.Context, role access.Role) *int64 {
	if !hasScreen(role, contracts.ConsoleCommonV1ScreenHandoffs) {
		return nil
	}
	n, err := h.c.Handoffs.HandoffsWaiting(ctx)
	if err != nil || n < 0 {
		h.c.Log.Warn("the number of handoffs waiting could not be read", "reason", "count")
		return nil
	}
	v := int64(n)
	return &v
}

// query reads the closed query of the list: filter, cursor and limit, each at most once and each valid. Anything else is refused before the database is asked.
func (h *handler) query(r *http.Request) (unopened bool, before int64, size int, ok bool) {
	q := r.URL.Query()
	for k, v := range q {
		if (k != "filter" && k != "cursor" && k != "limit") || len(v) != 1 {
			return false, 0, 0, false
		}
	}
	unopened, size = true, h.c.PageSize
	if v, has := q["filter"]; has {
		switch v[0] {
		case "UNOPENED":
		case "ALL":
			unopened = false
		default:
			return false, 0, 0, false
		}
	}
	if v, has := q["limit"]; has {
		n, err := strconv.Atoi(v[0])
		if err != nil || n < 1 || strconv.Itoa(n) != v[0] {
			return false, 0, 0, false
		}
		size = min(n, h.c.PageSizeMax)
	}
	if v, has := q["cursor"]; has {
		if len(v[0]) == 0 || len(v[0]) > maxCursor {
			return false, 0, 0, false
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(v[0])
		if err != nil || !cursorRe.Match(raw) {
			return false, 0, 0, false
		}
		n, err := strconv.ParseInt(string(raw[3:]), 10, 64)
		if err != nil || n < 1 {
			return false, 0, 0, false
		}
		before = n
	}
	return unopened, before, size, true
}

func (h *handler) handoffs(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasScreen(s.Role, contracts.ConsoleCommonV1ScreenHandoffs) {
		h.notFound(w)
		return
	}
	unopened, before, size, ok := h.query(r)
	if !ok {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	pg, err := h.c.Handoffs.Handoffs(r.Context(), h.c.Clock, unopened, before, size)
	if err != nil || pg.Waiting < 0 {
		h.c.Log.Warn("the handoffs could not be read", "reason", "handoffs")
		h.unavailable(w, "handoffs")
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.c.Log.Warn("the shell could not be read", "reason", "shell")
		h.unavailable(w, "handoffs")
		return
	}
	canOpen := hasAction(s.Role, contracts.ConsoleCommonV1ActionKindHandoffOpen)
	items := make([]contracts.ConsoleHandoffListV1ItemsItem, 0, len(pg.Rows))
	for _, row := range pg.Rows {
		it, ok := h.item(row, s, canOpen)
		if !ok { // a handoff the page cannot show is never dropped: the whole list is unavailable, and the operator's log says why
			h.c.Log.Warn("a handoff cannot be shown", "reason", "row")
			h.unavailable(w, "handoffs")
			return
		}
		items = append(items, it)
	}
	var since *contracts.CommonV2Timestamp
	if sh.KillSwitchOn && sh.KillSince != nil {
		ts := stamp(*sh.KillSince)
		since = &ts
	}
	filter := contracts.ConsoleHandoffListV1FilterALL
	if unopened {
		filter = contracts.ConsoleHandoffListV1FilterUNOPENED
	}
	out := contracts.ConsoleHandoffListV1{
		SchemaVersion: contracts.ConsoleHandoffListV1SchemaVersion10, AsOf: stamp(pg.AsOf), ListVersion: contracts.ConsoleCommonV1ListVersion(handoffVersion(items, int64(pg.Waiting))),
		KillSwitch: contracts.ConsoleCommonV1KillSwitchView{On: sh.KillSwitchOn, Since: since, ScopedBrakes: sh.ScopedBrakes},
		Filter:     filter, Waiting: int64(pg.Waiting), Items: items, Page: contracts.ConsoleCommonV1Page{Returned: int64(len(items))},
	}
	if pg.Next > 0 {
		c := base64.RawURLEncoding.EncodeToString([]byte("h1:" + strconv.FormatInt(pg.Next, 10)))
		out.Page.NextCursor = &c
	}
	h.json(w, out)
}

func ageText(d time.Duration) string {
	d = max(d, 0)
	switch {
	case d < time.Minute:
		return lessThanAMin
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// operatorLabel says who, as the backend says it: `You` for the person whose session this is, otherwise a reference masked to its last four characters. The Record keeps the verified subject.
func handoffOperator(openedBy, subject string) string {
	if openedBy == "operator:"+subject {
		return "You"
	}
	sub := strings.TrimPrefix(openedBy, "operator:")
	if len(sub) > 4 {
		sub = sub[len(sub)-4:]
	}
	return "Operator ****" + sub
}

// target gives the masked reference of a target the decision says it confirmed, and only when it is a single masked reference; anything else is `not confirmed` and shows nothing of it.
func target(r list.Row) contracts.ConsoleHandoffListV1ItemsItemTarget {
	not := contracts.ConsoleHandoffListV1ItemsItemTarget{Confirmed: false, Text: notConfirmed}
	if !r.TargetConfirmed {
		return not
	}
	_, masked, found := strings.Cut(r.TargetMasked, ":")
	if !found || !maskedRe.MatchString(masked) || digitRun.MatchString(masked) {
		return not
	}
	m := contracts.ConsoleCommonV1MaskedReference(masked)
	return contracts.ConsoleHandoffListV1ItemsItemTarget{Confirmed: true, ReferenceMasked: &m, Text: targetOK}
}

// item is one handoff of the page. The state is the one the Record proves: opened by a person; waiting (live mode, not opened, not verified); handed over (Outcome verified the step); decided in SHADOW; or
// decided in no mode in which a matter is handed off.
func (h *handler) item(r list.Row, s session.Session, canOpen bool) (contracts.ConsoleHandoffListV1ItemsItem, bool) {
	if !handoffRefRe.MatchString(r.Ref) {
		return contracts.ConsoleHandoffListV1ItemsItem{}, false
	}
	it := contracts.ConsoleHandoffListV1ItemsItem{HandoffRef: r.Ref, CreatedAt: stamp(r.CreatedAt), Target: target(r)}
	age := max(r.Age, 0)
	it.Age = contracts.ConsoleHandoffListV1ItemsItemAge{Seconds: int64(age / time.Second), Text: contracts.ConsoleCommonV1Label(ageText(age))}
	if investigation.MatchString(r.InvestigationID) {
		c := contracts.CommonV2InvestigationId(r.InvestigationID)
		it.ActionRef = &c
	}
	if r.Mode != "" {
		m := contracts.ConsoleCommonV1Mode(r.Mode)
		it.Mode = &m
	}
	if words, ok := h.c.Reasons.Reason(r.Reason); ok && plainText(words) {
		it.Reason = &contracts.ConsoleHandoffListV1ItemsItemReason{Text: contracts.ConsoleCommonV1PlainText(words)}
	}
	switch {
	case r.Mode == "SHADOW":
		it.State, it.StateText, it.WouldHave = contracts.ConsoleHandoffListV1ItemsItemStateWOULDHAVESHADOW, wordsShadow, true
	case !r.OpenedAt.IsZero():
		it.State, it.StateText = contracts.ConsoleHandoffListV1ItemsItemStateOPENED, wordsOpened
		it.Opened = &contracts.ConsoleHandoffListV1ItemsItemOpened{At: stamp(r.OpenedAt), By: contracts.ConsoleCommonV1OperatorLabel(handoffOperator(r.OpenedBy, s.Subject))}
	case r.Waiting:
		it.State, it.StateText, it.CanOpen = contracts.ConsoleHandoffListV1ItemsItemStateWAITINGTOBEOPENED, wordsWaiting, canOpen
	case r.Status == list.Delivered:
		it.State, it.StateText = contracts.ConsoleHandoffListV1ItemsItemStateHANDEDOVER, wordsClosed
	default:
		it.State, it.StateText = contracts.ConsoleHandoffListV1ItemsItemStateNOTHANDEDOFF, wordsNotMade
	}
	return it, true
}

// plainText is console-common.v1 PlainText: 1 to 200 characters, no control character, no run of five digits.
func plainText(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 200 || !utf8.ValidString(s) || digitRun.MatchString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// listVersion is an opaque version of the list as read: it changes when a handoff, its state or the count does.
func handoffVersion(items []contracts.ConsoleHandoffListV1ItemsItem, waiting int64) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.HandoffRef + ":" + string(it.State))
		if it.Opened != nil {
			b.WriteString(":" + string(it.Opened.At))
		}
		b.WriteString(",")
	}
	b.WriteString("|" + strconv.FormatInt(waiting, 10))
	sum := sha256.Sum256([]byte(b.String()))
	return "lv_" + hex.EncodeToString(sum[:8])
}

// json writes a response contract. A value that cannot be encoded is one unavailable, never a partial body.
func (h *handler) json(w http.ResponseWriter, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		h.unavailable(w, "encode")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}
