package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// wire_events_clarification.go gives the events feed its `clarification` event (EDG-02; A588, A757, A998; REQ-API-001, REQ-UI-002, REQ-AMB-004, REQ-AMB-006; INV-12, INV-21; AGENT-09, AGENT-13; PERD
// 40.1). The Record says that a question was asked and whether it is still the open one; its options come from the stored question Trust recorded; its words come from the tenant's own pack by key.
// A question that cannot be shown whole and in the pack's words is not shown: it is counted and logged by a fixed word, and nothing internal reaches the wire.

const (
	evtAsked       = "CLARIFICATION_REQUESTED"
	stateAwaiting  = orchestrator.State("AWAITING_CLARIFICATION")
	maxCardOptions = 4   // overlay-card.v1: options maxItems
	maxLabelRunes  = 160 // overlay-card.v1: label maxLength
	maxTextRunes   = 300 // overlay-card.v1 and clarification-view.v1: question maxLength
	maxIDDigits    = 4   // overlay-card.v1: an option_id holds at most four digits in all
)

// endsQuestion are the events after which a question asked before them is not the open one: it was answered or its options expired, a new version of the intent or a new candidate set replaced what it was
// about, or Trust decided again. It is what the answer route refuses as used or stale (AMB-03), so no question is shown that the route would not take.
var endsQuestion = map[string]bool{"CLARIFICATION_ANSWERED": true, "CLARIFICATION_EXPIRED": true, "INTENT_ADMITTED": true, "CANDIDATES_RESOLVED": true, evtDecision: true}

var (
	errAskedRow     = errors.New("cmd/core: a recorded question cannot be read")
	errQuestionRead = errors.New("cmd/core: the stored question could not be read")
	tenDigits       = regexp.MustCompile(`\p{Nd}(?:[^\p{L}\p{Nd}]*\p{Nd}){9}`)
	optionIDRe      = regexp.MustCompile(`\A[a-z0-9_]{1,32}\z`)
)

// askedRow is what the Record says of one question: identifiers, a mode, a round and two instants, never its words.
type askedRow struct {
	id, decision, slot, mode string
	node                     string // the node of the intent it was asked about: the latest admitted before it
	round                    int64
	at, expires              time.Time
}

// readAsked reads one CLARIFICATION_REQUESTED row. A row that does not have its facts is an error, never a guess.
func readAsked(r chain.Row) (*askedRow, error) {
	var body struct {
		At time.Time `json:"at"`
	}
	var p struct {
		ID       string    `json:"clarification_id"`
		Decision string    `json:"decision_id"`
		Slot     string    `json:"slot"`
		Mode     string    `json:"mode"`
		Round    int64     `json:"round"`
		Expires  time.Time `json:"expires_at"`
	}
	if r.Payload == nil || json.Unmarshal([]byte(r.Body), &body) != nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || p.ID == "" || p.ID != r.ObjectRef || p.Decision == "" || p.Slot == "" || p.Mode == "" ||
		p.Round < 1 || body.At.IsZero() || p.Expires.IsZero() {
		return nil, errAskedRow
	}
	return &askedRow{id: p.ID, decision: p.Decision, slot: p.Slot, mode: p.Mode, round: p.Round, at: body.At.UTC(), expires: p.Expires.UTC()}, nil
}

// openQuestion is the id of the question the investigation is waiting on, as the Record alone tells it, or "" when there is none. Only the latest question can be open. Whether its time has passed is not
// the Record's to say and is judged in eventQuestions.event.
func openQuestion(rows []chain.Row, corr, ref string) string {
	open := ""
	for _, r := range rows {
		switch {
		case r.CorrelationID != corr:
		case r.EventType == evtAsked:
			open = r.ObjectRef
		case endsQuestion[r.EventType]:
			open = ""
		case r.EventType == evtChange && r.ObjectRef == ref:
			if c, err := readChange(r); err != nil || c.to != stateAwaiting {
				open = "" // the investigation moved on, or lapsed
			}
		}
	}
	return open
}

// storedQuestions reads the question a clarification id names as the Trust login of one tenant (trustpg2.Clarifications).
type storedQuestions interface {
	ByID(ctx context.Context, tenantID, clarificationID string) (trustpg2.Asked, bool, error)
}

// questionWords is what one tenant's own packs say in the tenant's bound locale: the text of a question key, and the type of the slot that asks with it.
type questionWords struct {
	locale    string
	texts     explanation.Templates
	slotTypes map[string]contracts.IntentSlotV2SlotType // by question key
	asks      map[string][]slotAsk                      // the slots of each intent node, in the pack's order
}

// eventQuestions turns the open question into its event.
type eventQuestions struct {
	clock       clock.Clock
	stored      map[string]storedQuestions // by tenant: a tenant without a login has no reader and is never read with another's
	words       map[string]questionWords   // by tenant
	optionsLife lifetimeFor                // of the pack that declares the intent (A1972), as the answer route applies it
	withheld    *withheldQuestions
}

// The reasons a question is withheld: fixed words, the only thing the log says of it besides the pack's own key.
const (
	withheldNoLife    = "OPTIONS_LIFE"
	withheldNoReader  = "NO_TRUST_LOGIN"
	withheldNotStored = "NOT_STORED"
	withheldMismatch  = "RECORD_MISMATCH"
	withheldNoText    = "NO_TEXT"
	withheldUnsafe    = "NOT_SHOWABLE"
	withheldNoType    = "NO_SLOT_TYPE"
	withheldNoFrame   = "VIEW_NOT_FRAMED"
)

// event is the event of an open question, without its cursor. ok is false when there is nothing to show: its time has passed, or it is withheld (counted). A store that cannot be read is an error, so the
// stream ends and the reader comes back for the question; it is not skipped.
func (q *eventQuestions) event(ctx context.Context, tenantID, corr string, a *askedRow) (events.Event, bool, error) {
	if q == nil {
		return events.Event{}, false, nil // Trust is not composed here, so this process records no question
	}
	withhold := func(reason, key string) (events.Event, bool, error) {
		q.withheld.note(tenantID+"|"+a.id, reason, key)
		return events.Event{}, false, nil
	}
	now, ends := q.clock.Now(), a.expires
	if a.mode != string(contracts.ClarificationV1ModeSLOT) {
		life, err := q.optionsLife(ctx, tenantID, a.node)
		if err != nil || life <= 0 {
			return withhold(withheldNoLife, "")
		}
		if by := a.at.Add(life); by.Before(ends) {
			ends = by // the options stand for less time than the question (REQ-AMB-006): the card says when the answer stops counting
		}
	}
	if !now.Before(ends) {
		return events.Event{}, false, nil
	}
	reader, ok := q.stored[tenantID]
	if !ok {
		return withhold(withheldNoReader, "")
	}
	s, found, err := reader.ByID(ctx, tenantID, a.id)
	switch {
	case errors.Is(err, trustpg2.ErrClarificationAmbiguous):
		return withhold(withheldMismatch, "")
	case err != nil:
		return events.Event{}, false, errQuestionRead
	case !found:
		return withhold(withheldNotStored, "")
	case s.ClarificationID != a.id || s.DecisionID != a.decision || s.CorrelationID != corr || s.Slot != a.slot || s.Mode != a.mode || s.Round != a.round || !s.ExpiresAt.Equal(a.expires):
		return withhold(withheldMismatch, "")
	}
	words := q.words[tenantID]
	text, err := words.texts.Question(words.locale, s.QuestionKey)
	if err != nil {
		return withhold(withheldNoText, s.QuestionKey)
	}
	if !showable(text, maxTextRunes) {
		return withhold(withheldUnsafe, s.QuestionKey)
	}
	if s.Mode == string(contracts.ClarificationV1ModeSLOT) {
		kind, ok := words.slotTypes[s.QuestionKey]
		if !ok {
			return withhold(withheldNoType, s.QuestionKey)
		}
		e, ok := viewEvent(slotView(a, text, kind))
		if !ok {
			return withhold(withheldNoFrame, s.QuestionKey)
		}
		return e, true, nil
	}
	card, ok := optionsCard(a, s, text, ends)
	if !ok {
		return withhold(withheldUnsafe, s.QuestionKey)
	}
	return events.Event{Clarification: card}, true, nil
}

// optionsCard is the card of a question about candidates (overlay-card.v1): the stored option ids and masked labels, the none-of-these id and the time the options end. It names no candidate, set, slot,
// attribute, round or key: the card has no member for them. A label the contract refuses, or an id out of its form, gives no card: nothing is rewritten here.
func optionsCard(a *askedRow, s trustpg2.Asked, text string, ends time.Time) (*contracts.SseEventV1Clarification, bool) {
	if len(s.Options) < 1 || len(s.Options) > maxCardOptions || !optionID(s.NoneOptionID) {
		return nil, false
	}
	seen := map[string]bool{s.NoneOptionID: true}
	items := make([]contracts.OverlayCardV1ClarificationCardOptionsItem, 0, len(s.Options))
	for _, o := range s.Options {
		if !optionID(o.ID) || seen[o.ID] || !showable(o.Label, maxLabelRunes) {
			return nil, false
		}
		seen[o.ID] = true
		items = append(items, contracts.OverlayCardV1ClarificationCardOptionsItem{OptionId: o.ID, Label: o.Label})
	}
	return &contracts.SseEventV1Clarification{Event: "clarification", SchemaVersion: events.SchemaVersion, At: eventInstant(a.at), Card: contracts.OverlayCardV1ClarificationCard{
		CardType: "CLARIFICATION", SchemaVersion: events.SchemaVersion, ClarificationId: contracts.CommonV1ClarificationId(a.id), Question: text, Options: items, AllowNone: true,
		NoneOptionId: s.NoneOptionID, ExpiresAt: eventInstant(ends)}}, true
}

// slotView is the event of a question for one slot's value (clarification-view.v1 in sse-event.v2, A998): the text, the slot's abstract type and that the answer is text. It names no slot and no key.
func slotView(a *askedRow, text string, kind contracts.IntentSlotV2SlotType) *contracts.SseEventV2ClarificationView {
	return &contracts.SseEventV2ClarificationView{Event: "clarification", SchemaVersion: events.SchemaVersion, At: contracts.CommonV2Timestamp(eventInstant(a.at)), View: contracts.ClarificationViewV1{
		SchemaVersion: events.SchemaVersion, ClarificationId: contracts.CommonV1ClarificationId(a.id), Question: text, SlotType: kind, AcceptedInput: contracts.ClarificationViewV1AcceptedInputTEXT}}
}

// viewEvent puts a view in the route's event. The route has no member for one yet: noema#1397 adds events.Event.ClarificationView, and this then returns events.Event{ClarificationView: v}, true.
func viewEvent(_ *contracts.SseEventV2ClarificationView) (events.Event, bool) {
	return events.Event{}, false
}

func eventInstant(t time.Time) contracts.CommonV1Timestamp {
	return contracts.CommonV1Timestamp(t.UTC().Format(time.RFC3339Nano))
}

// showable reports whether a text may go to a person as it is: not blank, inside the contract's length, and with no digit run the card and view contracts refuse (A154, A317). That is stricter than the
// mask of the route, which leaves a whole timestamp and a grouped amount alone: a label that is a bare instant or `20,000.00` passes the mask and is not a valid card. The ten-digit rule is a little wider
// than the contract's: any mark but a letter joins the digits.
func showable(s string, maxRunes int) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxRunes && payloadguard.Mask(s) == s && !tenDigits.MatchString(s)
}

func optionID(s string) bool {
	digits := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	return digits <= maxIDDigits && optionIDRe.MatchString(s)
}

// withheldSeen bounds what withheldQuestions remembers; past it, it forgets and may count a question again.
const withheldSeen = 1024

// withheldQuestions counts the questions a person was asked and could not be shown, each once however often a stream asks again, and names the reason in the log. The core has no metric exporter yet.
type withheldQuestions struct {
	log  *slog.Logger
	mu   sync.Mutex
	n    uint64
	seen map[string]bool
}

func (w *withheldQuestions) note(question, reason, key string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	id := question + "|" + reason
	if w.seen[id] {
		return
	}
	if w.seen == nil || len(w.seen) >= withheldSeen {
		w.seen = map[string]bool{}
	}
	w.seen[id] = true
	w.n++
	if w.log != nil {
		w.log.Warn("clarification event withheld", "reason", reason, "question_key", key, "withheld", w.n)
	}
}

// Count is how many questions were withheld so far.
func (w *withheldQuestions) Count() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n
}
