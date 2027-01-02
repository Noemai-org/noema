package web

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-004, REQ-TRU-017; INV-04, INV-12, AGENT-13, AGENT-21; A1901 item 6, A1903, A2022): the actions screen's reads.
//
//	GET /console/v1/actions           ops, approver, audit: the actions of the tenant, newest change first, searched by masked reference, status, capability and date -> console-actions-list.v1
//	GET /console/v1/actions/{ref}     the same roles: one action as nine stages in a fixed order -> console-action-detail.v1
//
// An action is a masked projection of stored facts: no event, hash, payload or subject reaches the page (CONFLICT 1 of the design note: the reconstruction stays with the audit role and has its own route).
// An approver reads only an action that an approval was asked for. "Check again" is never offered here: it needs a governed re-read that the core does not have yet, and a button that does nothing is not shown.
// The status filter and the reference search act on what console/derive worked out, so the page is filled by reading further pages until it is full or the enterprise's scan bound is reached; the cursor then
// continues from where the scan stopped, and nothing is skipped or repeated.

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ActionItemSource is where the actions are read from: the database through the console login (console/read), or a test's.
type ActionItemSource interface {
	Actions(ctx context.Context, after *read.Cursor, size int) (read.ActionPage, error)
	Action(ctx context.Context, ref string) (derive.ActionFacts, time.Time, bool, error)
}

var (
	actionPathRe  = regexp.MustCompile(`\A/console/v1/actions/(inv_[0-9A-Za-z]{2,32})\z`)
	referenceRe   = regexp.MustCompile(`\A[A-Za-z0-9]{3,4}\z`)
	capabilityQRe = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	timeQRe       = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\z`)
	statusWord    = map[string]bool{"IN_PROGRESS": true, "WAITING_FOR_A_PERSON": true, "VERIFIED_RESOLVED": true, "HANDED_OFF": true, "REFUSED": true, "NOT_ACHIEVED": true, "OUTCOME_UNKNOWN": true, "EXPIRED": true, "ANSWERED_NO_ACTION": true}
)

func (h *handler) actionItemsOn() bool { return h.c.ActionItems != nil }

// actionFilter is the closed query of the list, checked.
type actionFilter struct {
	status, reference, capability string
	from, to                      *time.Time
}

func parseActionQuery(q map[string]string) (actionFilter, bool) {
	var f actionFilter
	if v, ok := q["state"]; ok {
		if !statusWord[v] {
			return f, false
		}
		f.status = v
	}
	if v, ok := q["reference"]; ok {
		if !referenceRe.MatchString(v) {
			return f, false
		}
		f.reference = strings.ToLower(v)
	}
	if v, ok := q["capability"]; ok {
		if !capabilityQRe.MatchString(v) || len(v) > 80 {
			return f, false
		}
		f.capability = v
	}
	for k, dst := range map[string]**time.Time{"from": &f.from, "to": &f.to} {
		if v, ok := q[k]; ok {
			t, err := time.Parse("2006-01-02T15:04:05Z", v)
			if err != nil || !timeQRe.MatchString(v) {
				return f, false
			}
			*dst = &t
		}
	}
	return f, true
}

func (f actionFilter) matches(c derive.ActionFacts) bool {
	if f.status != "" && string(derive.StatusOf(c)) != f.status {
		return false
	}
	if f.capability != "" && c.Capability != f.capability {
		return false
	}
	if f.reference != "" && !strings.HasSuffix(strings.ToLower(strings.TrimSpace(c.TargetMasked)), f.reference) {
		return false
	}
	started := c.UpdatedAt
	if c.StartedAt != nil {
		started = *c.StartedAt
	}
	return (f.from == nil || !started.Before(*f.from)) && (f.to == nil || !started.After(*f.to))
}

// mayRead says whether the role reads an action at all: an approver reads only an action that an approval was asked for.
func mayRead(r access.Role, c derive.ActionFacts) bool {
	return r != access.Approver || c.ApprovalRequestedAt != nil
}

func (h *handler) capabilityOf(c derive.ActionFacts) *contracts.ConsoleActionsListV1ItemsItemCapability {
	if !capabilityQRe.MatchString(c.Capability) {
		return nil
	}
	return &contracts.ConsoleActionsListV1ItemsItemCapability{Code: contracts.CommonV2PackId(c.Capability), Label: contracts.ConsoleCommonV1Label(h.capabilityLabel(c.Capability))}
}

func modeOf2(m string) *contracts.ConsoleCommonV1Mode {
	switch m {
	case "SHADOW", "ASSISTED", "GOVERNED":
		v := contracts.ConsoleCommonV1Mode(m)
		return &v
	}
	return nil
}

func (h *handler) actionItemOf(c derive.ActionFacts) (contracts.ConsoleActionsListV1ItemsItem, bool) {
	if !investigation.MatchString(c.Ref) {
		return contracts.ConsoleActionsListV1ItemsItem{}, false
	}
	started := c.UpdatedAt // an action with no start event on the Record shows its last change, never a made-up start
	if c.StartedAt != nil {
		started = *c.StartedAt
	}
	st := derive.StatusOf(c)
	it := contracts.ConsoleActionsListV1ItemsItem{ActionRef: contracts.CommonV2InvestigationId(c.Ref), StartedAt: stamp(started), Status: contracts.ConsoleActionsListV1ItemsItemStatus(st),
		StatusText: contracts.ConsoleCommonV1Label(derive.StatusWords(c)), Capability: h.capabilityOf(c), Mode: modeOf2(c.DecisionMode)}
	if c.TargetMasked != "" && !digitRun.MatchString(c.TargetMasked) {
		m := contracts.ConsoleCommonV1MaskedReference(c.TargetMasked)
		it.TargetMasked = &m
	}
	return it, true
}

func (h *handler) actionItemList(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasScreen(s.Role, contracts.ConsoleCommonV1ScreenActions) {
		h.notFound(w)
		return
	}
	q, ok := closedQuery(r, "state", "reference", "capability", "from", "to", "cursor", "limit")
	size, okSize := h.pageSize(q)
	f, okF := parseActionQuery(q)
	var after *read.Cursor
	if v, has := q["cursor"]; has {
		after, ok = decodeCursor("k1", v)
	}
	if !ok || !okSize || !okF {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	var (
		items []contracts.ConsoleActionsListV1ItemsItem
		next  *read.Cursor
		asOf  time.Time
	)
	scanned := 0
scan:
	for len(items) < size && scanned < h.c.ActionScanMax {
		pg, err := h.c.ActionItems.Actions(r.Context(), after, size)
		if err != nil {
			h.unavailable(w, "actions")
			return
		}
		asOf = pg.Now
		for _, c := range pg.Rows {
			scanned++
			after = &read.Cursor{At: c.UpdatedAt, ID: c.Ref}
			if !mayRead(s.Role, c) || !f.matches(c) {
				continue
			}
			it, ok := h.actionItemOf(c)
			if !ok {
				h.c.Log.Warn("an action cannot be shown", "reason", "row")
				h.unavailable(w, "actions")
				return
			}
			items = append(items, it)
			if len(items) == size {
				next = after // the page may hold more: the next page starts after this row
				break scan
			}
		}
		next = pg.Next
		if pg.Next == nil {
			break
		}
		after = pg.Next
	}
	if items == nil {
		items = []contracts.ConsoleActionsListV1ItemsItem{}
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.unavailable(w, "shell")
		return
	}
	if asOf.IsZero() {
		asOf = h.c.Clock.Now()
	}
	var key strings.Builder
	for _, it := range items {
		key.WriteString(string(it.ActionRef) + ":" + string(it.Status) + ",")
	}
	out := contracts.ConsoleActionsListV1{SchemaVersion: contracts.ConsoleActionsListV1SchemaVersion10, AsOf: stamp(asOf), ListVersion: contracts.ConsoleCommonV1ListVersion(listVersionOf(key.String())),
		KillSwitch: h.killView(sh), Items: items, Page: contracts.ConsoleCommonV1Page{Returned: int64(len(items)), NextCursor: encodeCursor("k1", next)}}
	h.sendTyped(w, out, &contracts.ConsoleActionsListV1{})
}

func (h *handler) killView(sh read.Shell) contracts.ConsoleCommonV1KillSwitchView {
	var since *contracts.CommonV2Timestamp
	if sh.KillSwitchOn && sh.KillSince != nil {
		ts := stamp(*sh.KillSince)
		since = &ts
	}
	return contracts.ConsoleCommonV1KillSwitchView{On: sh.KillSwitchOn, Since: since, ScopedBrakes: sh.ScopedBrakes}
}

func (h *handler) actionItemOne(w http.ResponseWriter, r *http.Request, ref string) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasScreen(s.Role, contracts.ConsoleCommonV1ScreenActions) {
		h.notFound(w)
		return
	}
	c, asOf, found, err := h.c.ActionItems.Action(r.Context(), ref)
	if err != nil {
		h.unavailable(w, "action")
		return
	}
	if !found || !mayRead(s.Role, c) { // missing, another tenant's and not yours are one answer
		h.notFound(w)
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.unavailable(w, "shell")
		return
	}
	stages := derive.StagesOf(c)
	out := contracts.ConsoleActionDetailV1{SchemaVersion: contracts.ConsoleActionDetailV1SchemaVersion10, AsOf: stamp(asOf), ActionRef: contracts.CommonV2InvestigationId(c.Ref), Status: contracts.ConsoleActionDetailV1Status(derive.StatusOf(c)),
		StatusText: contracts.ConsoleCommonV1Label(derive.StatusWords(c)), KillSwitch: h.killView(sh), Stages: make([]contracts.ConsoleActionDetailV1Stage, 0, len(stages)),
		CheckAgain: false, FullRecordAvailable: s.Role == access.Audit}
	for _, st := range stages {
		cs := contracts.ConsoleActionDetailV1Stage{Kind: contracts.ConsoleActionDetailV1StageKind(st.Kind), State: contracts.ConsoleActionDetailV1StageState(st.State), Text: contracts.ConsoleCommonV1PlainText(st.Text), Facts: []contracts.ConsoleCommonV1Fact{}}
		if st.At != nil {
			ts := stamp(*st.At)
			cs.At = &ts
		}
		out.Stages = append(out.Stages, cs)
	}
	h.sendTyped(w, out, &contracts.ConsoleActionDetailV1{})
}
