package main

// EDG-02 (A588, A757, A998; REQ-API-001, REQ-UI-002, REQ-AMB-004, REQ-AMB-006; INV-12, INV-21; AGENT-09, AGENT-13; PERD 40.1): the events feed shows the one open question of an investigation, from the
// Record and the stored question, in the pack's words, and nothing when it is answered, replaced, expired or cannot be shown whole. Every identifier, label and text here is SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	evqID   = "clr_AA11"
	evqKey  = "pack.ask.which_one"
	evqText = "Which one do you mean?"
	evqSlot = "pack.ask.day"
)

var evqAsked = time.Date(2026, 11, 12, 9, 0, 2, 0, time.UTC)

// evRow is any other event of the correlation.
func evRow(kind, ref string) chain.Row {
	p := `{}`
	return chain.Row{EventType: kind, Actor: "core-trust", CorrelationID: evCorr, ObjectRef: ref, Body: `{"at":"2026-11-12T09:00:04.000Z"}`, Payload: &p}
}

func evAdmitted(node string) chain.Row {
	r := evRow("INTENT_ADMITTED", "int_AA11")
	p := fmt.Sprintf(`{"intent_node":%q,"intent_id":"int_AA11","version":1}`, node)
	r.Payload = &p
	return r
}

func evAskedRow(id, mode string, round int) chain.Row {
	p := fmt.Sprintf(`{"clarification_id":%q,"decision_id":"dec_AA11","slot":"subject","mode":%q,"round":%d,"expires_at":"2026-11-15T09:00:02Z"}`, id, mode, round)
	return chain.Row{EventType: "CLARIFICATION_REQUESTED", Actor: "core-trust", CorrelationID: evCorr, ObjectRef: id, Body: `{"at":"2026-11-12T09:00:02.000Z"}`, Payload: &p}
}

// evqRows is an investigation that waits on a question: understanding, working, the question, needs_input.
func evqRows(mode string) []chain.Row {
	return []chain.Row{ownRows()[0], evChange(evCorr, evInv, "INTERPRETING", 0), evAdmitted("node.a"), evChange(evCorr, evInv, "EVALUATING", 1), evRow("CANDIDATES_RESOLVED", "cns_AA11"),
		evDecision(evCorr, `[]`), evAskedRow(evqID, mode, 1), evChange(evCorr, evInv, "AWAITING_CLARIFICATION", 3)}
}

type evqStore struct {
	mu    sync.Mutex
	asked []string
	q     trustpg2.Asked
	none  bool
	err   error
}

func (s *evqStore) ByID(ctx context.Context, tenantID, id string) (trustpg2.Asked, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := ctx.Deadline(); !ok {
		return trustpg2.Asked{}, false, errors.New("no deadline")
	}
	s.asked = append(s.asked, tenantID+" "+id)
	return s.q, !s.none, s.err
}

func evqStored(mode string) trustpg2.Asked {
	q := trustpg2.Asked{ClarificationID: evqID, DecisionID: "dec_AA11", CorrelationID: evCorr, IntentID: "int_AA11", IntentHash: "sha256:h", Slot: "subject", Mode: mode, QuestionKey: evqKey, Round: 1,
		ExpiresAt: evqAsked.Add(72 * time.Hour), CandidateSetID: "cns_AA11", CandidateSetVersion: 1, Attribute: "hour", NoneOptionID: "opt_none",
		Options: []trustpg2.AskedOption{{ID: "opt_1", Label: "today at 08:10, ending 4821"}, {ID: "opt_2", Label: "today at 09:30, ending 7710"}}}
	if mode == "SLOT" {
		q.QuestionKey, q.CandidateSetID, q.CandidateSetVersion, q.Attribute, q.NoneOptionID, q.Options = evqSlot, "", 0, "", "", nil
	}
	return q
}

type evqWorld struct {
	t     *testing.T
	feed  *recordFeed
	store *evqStore
	clk   *clock.Manual
	log   *bytes.Buffer
	rows  map[string][]chain.Row
}

func newEvqWorld(t *testing.T, mode string) *evqWorld {
	t.Helper()
	texts, err := explanation.ParseTemplates(map[string][]byte{"en-NG": []byte(`{"` + evqKey + `": "` + evqText + `", "` + evqSlot + `": "On which day was it?"}`)})
	if err != nil {
		t.Fatal(err)
	}
	w := &evqWorld{t: t, store: &evqStore{q: evqStored(mode)}, clk: clock.NewManual(evqAsked.Add(time.Minute)), log: &bytes.Buffer{}, rows: map[string][]chain.Row{evTen: evqRows(mode)}}
	w.feed = newFeed(t, w.rows, 10, nil)
	w.feed.questions = &eventQuestions{clock: w.clk, stored: map[string]storedQuestions{evTen: w.store},
		words:       map[string]questionWords{evTen: {locale: "en-NG", texts: texts, slotTypes: map[string]contracts.IntentSlotV2SlotType{evqSlot: contracts.IntentSlotV2SlotTypeTimeRef}}},
		optionsLife: func(context.Context, string, string) (time.Duration, error) { return 10 * time.Minute, nil }, withheld: &withheldQuestions{log: slog.New(slog.NewTextHandler(w.log, nil))}}
	return w
}

func (w *evqWorld) since(after int64) events.Batch {
	w.t.Helper()
	b, err := w.feed.Since(evCtx(w.t), princ(evTen, evOwner), evInv, after)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// told names each event of a batch with its cursor.
func told(b events.Batch) string {
	var out []string
	for _, e := range b.Events {
		switch {
		case e.Clarification != nil:
			out = append(out, fmt.Sprintf("%d:ask %s", e.Cursor, e.Clarification.Card.ClarificationId))
		case e.ClarificationView != nil:
			out = append(out, fmt.Sprintf("%d:ask for a value %s", e.Cursor, e.ClarificationView.View.ClarificationId))
		case e.Progress != nil:
			out = append(out, fmt.Sprintf("%d:%s", e.Cursor, e.Progress.State))
		default:
			out = append(out, fmt.Sprintf("%d:?", e.Cursor))
		}
	}
	return strings.Join(out, ", ")
}

// REQ-UI-002, REQ-AMB-006, PERD 40.1: the event is exactly the card, in its place among the events: the pack's text, the stored ids and labels, the none-of-these id and the time the options end, which is
// earlier than the question's own. Nothing else of the question is in it.
func TestEDG02TheOpenQuestionIsOneCardWithOnlyWhatAPersonMaySee(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	b := w.since(0)
	if got := told(b); got != "1:understanding, 2:working, 3:ask clr_AA11, 4:needs_input" || b.Done {
		t.Fatalf("events %s, done %v; want the question third", got, b.Done)
	}
	raw, err := json.Marshal(b.Events[2].Clarification)
	want := `{"event":"clarification","schema_version":"1.0","at":"2026-11-12T09:00:02Z","card":{"card_type":"CLARIFICATION","schema_version":"1.0","clarification_id":"clr_AA11","question":"Which one do you mean?",` +
		`"options":[{"option_id":"opt_1","label":"today at 08:10, ending 4821"},{"option_id":"opt_2","label":"today at 09:30, ending 7710"}],"allow_none":true,"none_option_id":"opt_none","expires_at":"2026-11-12T09:10:02Z"}}`
	if err != nil || string(raw) != want {
		t.Errorf("the event is\n%s\nwant\n%s", raw, want)
	}
	if w.feed.questions.withheld.Count() != 0 || w.log.Len() != 0 {
		t.Errorf("withheld %d, log %s", w.feed.questions.withheld.Count(), w.log)
	}
	w.store.q.ExpiresAt = evqAsked.Add(5 * time.Minute)
	p := strings.Replace(*w.rows[evTen][6].Payload, "2026-11-15T09:00:02Z", "2026-11-12T09:05:02Z", 1)
	w.rows[evTen][6].Payload = &p
	if b := w.since(2); b.Events[0].Clarification == nil || b.Events[0].Clarification.Card.ExpiresAt != "2026-11-12T09:05:02Z" {
		t.Errorf("a question that ends before its options: %+v", b.Events[0].Clarification)
	}
}

// REQ-API-001: a reader that saw the question is not sent it again, and the store is not asked for it again.
func TestEDG02AReaderThatComesBackIsNotToldTwice(t *testing.T) {
	w := newEvqWorld(t, "ATTRIBUTE")
	if got := told(w.since(2)); got != "3:ask clr_AA11, 4:needs_input" {
		t.Errorf("from before the question: %s", got)
	}
	for _, after := range []int64{3, 4} {
		if got := told(w.since(after)); strings.Contains(got, "ask") {
			t.Errorf("after %d: %s", after, got)
		}
	}
	if _, err := w.feed.Since(evCtx(t), princ(evTen, evOwner), evInv, 5); !errors.Is(err, events.ErrNotFound) {
		t.Errorf("a cursor beyond the last event: %v", err)
	}
	if len(w.store.asked) != 1 || w.store.asked[0] != evTen+" "+evqID {
		t.Errorf("the store was asked %v; want once, for the tenant's own question", w.store.asked)
	}
}

// A591, A803, PUS-02, REQ-AMB-006: a question that was answered, replaced, decided over, lapsed or left behind is not shown, and its place stays taken, so no later event's cursor moves.
func TestEDG02AQuestionThatIsNotOpenIsNotShownAndMovesNoCursor(t *testing.T) {
	for name, after := range map[string]chain.Row{
		"answered":                evRow("CLARIFICATION_ANSWERED", evqID),
		"options expired":         evRow("CLARIFICATION_EXPIRED", evqID),
		"a new version":           evRow("INTENT_ADMITTED", "int_AA11"),
		"a new candidate set":     evRow("CANDIDATES_RESOLVED", "cns_BB22"),
		"decided again":           evDecision(evCorr, `[]`),
		"dormant":                 evChange(evCorr, evInv, "DORMANT", 5),
		"the investigation moved": evChange(evCorr, evInv, "INTERPRETING", 5),
	} {
		w := newEvqWorld(t, "OPTIONS")
		w.rows[evTen] = append(w.rows[evTen], after)
		b := w.since(3)
		if got := told(w.since(0)); strings.Contains(got, "ask") || !strings.HasPrefix(got, "1:understanding, 2:working, 4:needs_input") {
			t.Errorf("%s: %s", name, got)
		}
		if len(b.Events) == 0 || b.Events[0].Cursor != 4 || len(w.store.asked) != 0 || w.feed.questions.withheld.Count() != 0 {
			t.Errorf("%s: after the question's place %s, store asked %v", name, told(b), w.store.asked)
		}
	}
	other := newEvqWorld(t, "OPTIONS") // another conversation's events, and another investigation's, end nothing here
	stray := evRow("CLARIFICATION_ANSWERED", evqID)
	stray.CorrelationID = "corr_BB22"
	other.rows[evTen] = append(other.rows[evTen], stray, evChange(evCorr, "inv_FF66", "EXECUTING", 7))
	if got := told(other.since(2)); !strings.HasPrefix(got, "3:ask") {
		t.Errorf("another conversation closed the question: %s", got)
	}
}

// US-02: of two questions only the latest is shown, once.
func TestEDG02OnlyTheLatestQuestionIsShown(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	w.rows[evTen] = append(w.rows[evTen], evRow("CLARIFICATION_ANSWERED", evqID), evRow("INTENT_ADMITTED", "int_AA11"), evRow("CANDIDATES_RESOLVED", "cns_BB22"), evDecision(evCorr, `[]`), evAskedRow("clr_BB22", "OPTIONS", 2))
	w.store.q.ClarificationID, w.store.q.Round = "clr_BB22", 2
	if got := told(w.since(0)); got != "1:understanding, 2:working, 4:needs_input, 5:ask clr_BB22" {
		t.Errorf("%s", got)
	}
	if got := told(w.since(3)); got != "4:needs_input, 5:ask clr_BB22" {
		t.Errorf("a reader that saw the first: %s", got)
	}
	w.rows[evTen] = append(evqRows("OPTIONS"), evAskedRow("clr_BB22", "OPTIONS", 2)) // the second was asked while the first still stood
	if got := told(w.since(0)); strings.Count(got, "ask") != 1 || !strings.HasSuffix(got, "5:ask clr_BB22") {
		t.Errorf("two standing questions: %s", got)
	}
}

// REQ-AMB-006: the options end at the pack's life, to the moment, also before the Record says so; the store is not asked for them.
func TestEDG02ExpiredOptionsAreNotShownBeforeTheRecordSaysSo(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	w.clk.Advance(9*time.Minute - time.Nanosecond)
	if got := told(w.since(2)); !strings.HasPrefix(got, "3:ask") {
		t.Errorf("just before the end: %s", got)
	}
	w.clk.Advance(time.Nanosecond)
	if got := told(w.since(2)); got != "4:needs_input" || len(w.store.asked) != 1 || w.feed.questions.withheld.Count() != 0 {
		t.Errorf("at the end: %s, store asked %v", got, w.store.asked)
	}
}

// AGENT-13, PERD 40.1, AGENT-09: a question that cannot be shown whole, in the pack's words and as the Record has it, is not shown; it is counted once, named by a fixed word, and neither the wire nor the log
// carries its key's owner, labels or ids. The other events go on.
func TestEDG02AQuestionThatCannotBeShownIsWithheldCountedAndNamed(t *testing.T) {
	words := func(edit func(*questionWords)) func(*evqWorld) {
		return func(w *evqWorld) {
			q := w.feed.questions.words[evTen]
			edit(&q)
			w.feed.questions.words[evTen] = q
		}
	}
	text := func(s string) func(*evqWorld) {
		return words(func(q *questionWords) {
			raw, _ := json.Marshal(map[string]string{evqKey: s})
			q.texts, _ = explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
		})
	}
	stored := func(edit func(*trustpg2.Asked)) func(*evqWorld) {
		return func(w *evqWorld) { edit(&w.store.q) }
	}
	for name, c := range map[string]struct {
		reason string
		tweak  func(*evqWorld)
	}{
		"no text for the key":     {"NO_TEXT", stored(func(q *trustpg2.Asked) { q.QuestionKey = "pack.ask.other" })},
		"no locale":               {"NO_TEXT", words(func(q *questionWords) { q.locale = "" })},
		"another locale":          {"NO_TEXT", words(func(q *questionWords) { q.locale = "yo" })},
		"a tenant with no words":  {"NO_TEXT", func(w *evqWorld) { delete(w.feed.questions.words, evTen) }},
		"a text over the limit":   {"NOT_SHOWABLE", text(strings.Repeat("a", 301))},
		"a text with a digit run": {"NOT_SHOWABLE", text("Is it 0123456789?")},
		"no life of the options": {"OPTIONS_LIFE", func(w *evqWorld) {
			w.feed.questions.optionsLife = func(context.Context, string, string) (time.Duration, error) { return 0, errNoLifetime }
		}},
		"no Trust login":       {"NO_TRUST_LOGIN", func(w *evqWorld) { w.feed.questions.stored = map[string]storedQuestions{"ten_bb": w.store} }},
		"not stored":           {"NOT_STORED", func(w *evqWorld) { w.store.none = true }},
		"stored twice":         {"RECORD_MISMATCH", func(w *evqWorld) { w.store.err = trustpg2.ErrClarificationAmbiguous }},
		"another id":           {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.ClarificationID = "clr_BB22" })},
		"another decision":     {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.DecisionID = "dec_BB22" })},
		"another conversation": {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.CorrelationID = "corr_BB22" })},
		"another slot":         {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.Slot = "other" })},
		"another mode":         {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.Mode = "ATTRIBUTE" })},
		"another round":        {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.Round = 2 })},
		"another expiry":       {"RECORD_MISMATCH", stored(func(q *trustpg2.Asked) { q.ExpiresAt = q.ExpiresAt.Add(time.Second) })},
		"no options":           {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options = nil })},
		"five options": {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) {
			q.Options = append(q.Options, trustpg2.AskedOption{ID: "opt_3", Label: "c"}, trustpg2.AskedOption{ID: "opt_4", Label: "d"}, trustpg2.AskedOption{ID: "opt_5", Label: "e"})
		})},
		"an unmasked label":       {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = "ending 0123456789" })},
		"a bare instant":          {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = "2026-11-18T08:10:00Z" })},
		"a grouped amount":        {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = "20,000.00" })},
		"ten digits with commas":  {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = "1,234,567,890" })},
		"a blank label":           {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = " " })},
		"a label over the limit":  {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].Label = strings.Repeat("a", 161) })},
		"two options with one id": {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].ID = "opt_1" })},
		"an option that is none":  {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].ID = "opt_none" })},
		"an id out of its form":   {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].ID = "Opt:2" })},
		"an id with many digits":  {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.Options[1].ID = "opt_1_23_45" })},
		"no none-of-these id":     {"NOT_SHOWABLE", stored(func(q *trustpg2.Asked) { q.NoneOptionID = "" })},
	} {
		w := newEvqWorld(t, "OPTIONS")
		c.tweak(w)
		for range 2 {
			if got := told(w.since(0)); got != "1:understanding, 2:working, 4:needs_input" {
				t.Errorf("%s: %s", name, got)
			}
		}
		log := w.log.String()
		if w.feed.questions.withheld.Count() != 1 || strings.Count(log, "\n") != 1 || !strings.Contains(log, "reason="+c.reason+" ") {
			t.Errorf("%s: withheld %d, log %q; want one line with %s", name, w.feed.questions.withheld.Count(), log, c.reason)
		}
		for _, secret := range []string{evqID, "dec_AA11", evCorr, evTen, evOwner, "ending", "0123456789"} {
			if strings.Contains(log, secret) {
				t.Errorf("%s: the log holds %q: %s", name, secret, log)
			}
		}
	}
}

// INV-16: a store that cannot be read ends the read with an error that names no cause, so the reader comes back for the question; it is never skipped as if it had not been asked.
func TestEDG02AStoreThatCannotBeReadIsAnErrorNotASkippedQuestion(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	w.store.err = errors.New("pq: password authentication failed for user secret_user")
	if b, err := w.feed.Since(evCtx(t), princ(evTen, evOwner), evInv, 0); !errors.Is(err, errQuestionRead) || len(b.Events) != 0 || strings.Contains(err.Error(), "secret") {
		t.Errorf("%+v, %v", b, err)
	}
	w.store.err = nil
	if got := told(w.since(2)); !strings.HasPrefix(got, "3:ask") {
		t.Errorf("once it can be read: %s", got)
	}
	for name, edit := range map[string][2]string{"no id": {`"clarification_id":"clr_AA11",`, ``}, "another id": {evqID, "clr_BB22"}, "no decision": {`dec_AA11`, ``}, "no slot": {`"subject"`, `""`}, "no mode": {`OPTIONS`, ``},
		"round zero": {`"round":1`, `"round":0`}, "no expiry": {`,"expires_at":"2026-11-15T09:00:02Z"`, ``}, "a bad expiry": {`2026-11-15T09:00:02Z`, `soon`}} {
		bad := newEvqWorld(t, "OPTIONS")
		p := strings.Replace(*bad.rows[evTen][6].Payload, edit[0], edit[1], 1)
		bad.rows[evTen][6].Payload = &p
		if _, err := bad.feed.Since(evCtx(t), princ(evTen, evOwner), evInv, 0); !errors.Is(err, errAskedRow) {
			t.Errorf("%s: %v; want an error, never a guess", name, err)
		}
	}
}

// INV-12, REQ-SEC-004: another person and another tenant are told the conversation does not exist, and the question is not looked up for them.
func TestEDG02AnotherPersonOrTenantIsToldNothingOfTheQuestion(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	w.rows["ten_bb"] = nil
	for _, p := range [][2]string{{evTen, "usr_2"}, {"ten_bb", evOwner}} {
		if b, err := w.feed.Since(evCtx(t), princ(p[0], p[1]), evInv, 0); !errors.Is(err, events.ErrNotFound) || len(b.Events) != 0 {
			t.Errorf("%v: %+v, %v", p, b, err)
		}
	}
	if len(w.store.asked) != 0 || w.feed.questions.withheld.Count() != 0 {
		t.Errorf("the store was asked %v", w.store.asked)
	}
}

// A998: a question for one slot's value is sent as clarification-view.v1, which names no slot, key or expiry, never as a card.
func TestEDG02ASlotQuestionIsSentAsAView(t *testing.T) {
	w := newEvqWorld(t, "SLOT")
	w.feed.questions.optionsLife = func(context.Context, string, string) (time.Duration, error) {
		t.Error("a slot question has no options")
		return 0, nil
	}
	w.clk.Advance(time.Hour)
	if got := told(w.since(0)); got != "1:understanding, 2:working, 3:ask for a value clr_AA11, 4:needs_input" || w.feed.questions.withheld.Count() != 0 {
		t.Errorf("%s; log %s", got, w.log)
	}
	raw, err := json.Marshal(slotView(&askedRow{id: evqID, at: evqAsked}, "On which day was it?", contracts.IntentSlotV2SlotTypeTimeRef))
	want := `{"event":"clarification","schema_version":"1.0","at":"2026-11-12T09:00:02Z","view":{"schema_version":"1.0","clarification_id":"clr_AA11","question":"On which day was it?","slot_type":"TimeRef","accepted_input":"TEXT"}}`
	if err != nil || string(raw) != want {
		t.Errorf("the view is\n%s\nwant\n%s", raw, want)
	}
	no := newEvqWorld(t, "SLOT")
	clear(no.feed.questions.words[evTen].slotTypes)
	if no.since(0); !strings.Contains(no.log.String(), "reason=NO_SLOT_TYPE ") {
		t.Errorf("no type: %s", no.log)
	}
}

// A1972: the options stand for the time of the pack that declares the intent the question was asked about, which the Record names; a question the Record names no intent for has no node.
func TestEDG02TheOptionsLifeIsAskedForTheIntentTheQuestionIsAbout(t *testing.T) {
	for name, c := range map[string]struct {
		admitted []chain.Row
		want     string
	}{
		"the intent":            {[]chain.Row{evAdmitted("node.a")}, "ten_aa node.a"},
		"the latest version":    {[]chain.Row{evAdmitted("node.a"), evAdmitted("node.b")}, "ten_aa node.b"},
		"an unreadable version": {[]chain.Row{evAdmitted("node.a"), evRow("INTENT_ADMITTED", "int_AA11")}, "ten_aa "},
		"none":                  {nil, "ten_aa "},
	} {
		w := newEvqWorld(t, "OPTIONS")
		rows := w.rows[evTen]
		w.rows[evTen] = slices.Concat(rows[:2:2], c.admitted, rows[3:])
		asked := ""
		w.feed.questions.optionsLife = func(_ context.Context, tenant, node string) (time.Duration, error) {
			asked = tenant + " " + node
			return 10 * time.Minute, nil
		}
		if w.since(0); asked != strings.Replace(c.want, "ten_aa", evTen, 1) {
			t.Errorf("%s: asked for %q; want %q", name, asked, c.want)
		}
	}
}

// The batch cap holds with a question in it, the stream is not done while a person is asked, and a process without Trust emits no question.
func TestEDG02TheCapHoldsAndAProcessWithoutTrustAsksNothing(t *testing.T) {
	w := newEvqWorld(t, "OPTIONS")
	w.feed.maxBatch = 3
	if got := told(w.since(0)); got != "1:understanding, 2:working, 3:ask clr_AA11" {
		t.Errorf("%s", got)
	}
	w.feed.questions = nil
	if got := told(w.since(0)); got != "1:understanding, 2:working, 4:needs_input" {
		t.Errorf("no Trust: %s", got)
	}
}

// Streams share the counter: a question is counted once whoever asks, and the memory of what was counted is bounded.
func TestEDG02TheWithheldCountIsSharedAndBounded(t *testing.T) {
	var q withheldQuestions
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				q.note(fmt.Sprintf("clr_%d", i), withheldNoText, evqKey)
			}
		}()
	}
	wg.Wait()
	if q.Count() != 100 {
		t.Errorf("counted %d, want 100", q.Count())
	}
	for i := range 2 * withheldSeen {
		q.note(fmt.Sprintf("clr_more%d", i), withheldNoText, evqKey)
	}
	if len(q.seen) > withheldSeen {
		t.Errorf("remembers %d", len(q.seen))
	}
}
