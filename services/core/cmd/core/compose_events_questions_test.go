package main

// EDG-02 (A588, A757, A998; REQ-API-001, REQ-UI-002, REQ-AMB-004, US-02; INV-12, INV-14, INV-16; AGENT-13): a question the composed Trust recorded reaches the person who was asked, through the edge and the
// mounted events route, over a real PostgreSQL, the Record chain and the stored question. The enterprise rows and the question texts of the synthetic pack are SYNTHETIC; the shipped pack is real.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const evqInv = "inv_synth01"

// evqSet is the set of a tenant bound to one pack in one locale.
func evqSet(t *testing.T, members map[string][]byte, locale string) packset.Set {
	t.Helper()
	s, err := packset.Resolve([]packset.Binding{{Ref: "one@1", ManifestSHA256: setsHashOne, Locale: locale}}, []packset.Verified{{Ref: "one@1", ManifestSHA256: setsHashOne, Members: members}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// evqWriters are the logins of the two identities whose events this test adds: the edge's and the workflows'.
type evqWriters struct {
	*ansWorld
	pools map[string]*pgxpool.Pool
	apps  map[string]*chain.Appender
}

func newEvqWriters(a *ansWorld) evqWriters {
	store := a.in.rec.stores[clzTenant]
	return evqWriters{a, map[string]*pgxpool.Pool{"core-edge": testpg.EmitterLogin(a.t, a.admin, a.dsn, clzTenant, "core-edge"), "core-workflows": store.Pool.(*pgxpool.Pool)},
		map[string]*chain.Appender{"core-edge": {Clock: a.clk, IDs: ids.New(a.clk, nil), Signers: recordsig.For(a.t, a.admin, "edg02", nil, "core-edge")}, "core-workflows": store.Appender}}
}

// append puts one event of the investigation on the Record, as the identity that writes it.
func (a evqWriters) append(by, actor, kind, ref string, payload map[string]any) {
	a.t.Helper()
	tx, err := a.pools[by].Begin(clzCtx(a.t))
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(a.t.Context())) }()
	if _, err := a.apps[by].Append(clzCtx(a.t), tx, chain.Event{TenantID: clzTenant, CorrelationID: ansCorr, WrittenBy: by, Actor: actor, EventType: kind, ObjectRef: ref, Payload: payload}); err != nil {
		a.t.Fatalf("append %s: %v", kind, err)
	}
	if err := tx.Commit(clzCtx(a.t)); err != nil {
		a.t.Fatal(err)
	}
}

func (a evqWriters) moved(to string) {
	a.append("core-workflows", "core-workflows", evtChange, evqInv, map[string]any{"investigation_id": evqInv, "from": "RECEIVED", "to": to, "from_version": 1, "to_version": 2})
}

// begin records what a run records before Trust is asked: the person's input and the first states.
func (a evqWriters) begin() {
	a.append("core-edge", chain.StoredKind("end_user")+":"+clzUser, evtInput, "recev_synth01", map[string]any{"channel": "text", "locale": "en-NG", "request_id": clzTurn + "0"})
	a.moved("INTERPRETING")
	a.moved("EVALUATING")
}

type evqDeadline struct{ *httptest.ResponseRecorder }

func (evqDeadline) SetWriteDeadline(time.Time) error { return nil }

// stream is one read of the mounted route, which ends after the first batch.
func (a evqWriters) stream(q *eventQuestions, tenant, user, lastID string) (int, string) {
	a.t.Helper()
	table, err := orchestrator.LoadTable()
	if err != nil {
		a.t.Fatal(err)
	}
	feed := &recordFeed{read: readVerifiedChain(a.records), table: table, maxBatch: 32, readTimeout: 5 * time.Second, questions: q}
	clk := clock.NewManual(apiEpoch)
	h, err := events.New(events.Options{Feed: feed, Mask: redaction.New().MaskIdentifiers, Wait: func(context.Context, time.Duration) error { return errors.New("one batch") }, Clock: clk, Poll: time.Second, MaxStream: time.Minute,
		MaxEventBytes: 4096, WriteTimeout: time.Second, MaxStreams: 8, MaxStreamsPerPrincipal: 2, MaxBatch: 32})
	if err != nil {
		a.t.Fatal(err)
	}
	return a.read(a.t.Context(), h, tenant, user, lastID)
}

// read asks the handler for the conversation through the edge, as the person the token names.
func (a evqWriters) read(ctx context.Context, h http.Handler, tenant, user, lastID string) (int, string) {
	a.t.Helper()
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(a.t, a.iss)
	e[edge.EnvTenants] = clzTenant + ",ten_bb"
	api, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{{Pattern: events.Route, Roles: rolesEndUser, Handler: h}})
	if err != nil {
		a.t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/conversations/"+evqInv+"/events", nil)
	req.Header.Set("Authorization", a.token(tenant, user))
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	rec := evqDeadline{httptest.NewRecorder()}
	api.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (a evqWriters) questions(set packset.Set, log *bytes.Buffer) *eventQuestions {
	return newEventQuestions(eventQuestionsIn{Clock: a.clk, Logins: a.trust, Sets: map[string]packset.Set{clzTenant: set}, Texts: templatesFromSets, Clar: a.in.clar, Logger: slog.New(slog.NewTextHandler(log, nil))})
}

// worded is the source of a tenant whose SYNTHETIC pack has a text for the question's key.
func (a evqWriters) worded(c contracts.ClarificationV1, log *bytes.Buffer) *eventQuestions {
	return a.questions(evqSet(a.t, map[string][]byte{"pack": []byte(`{}`), "explanation:x/en-NG.json": []byte(`{"` + c.QuestionKey + `": "Which one do you mean?"}`), "explanation:x/en-NG.forbidden.json": []byte(setsForbiddenOne),
		"limits:x/m.json": []byte(setsLimits)}, "en-NG"), log)
}

// A1972, A154: two matches told apart by time carry a time in the pack's own local form, which a card may show, so the person is shown the question.
func TestEDG02AQuestionAboutTwoTimesIsShownInThePacksLocalForm(t *testing.T) {
	a := newEvqWriters(newAnsWorld(t))
	a.begin()
	c, log := a.question(1), &bytes.Buffer{}
	q := a.worded(c, log)
	if code, body := a.stream(q, clzTenant, clzUser, ""); code != http.StatusOK || !strings.Contains(body, `"label":"18 Nov, 09:10"`) || !strings.Contains(body, `"label":"18 Nov, 10:30"`) || q.withheld.Count() != 0 {
		t.Errorf("status %d; withheld %d %s; stream\n%s", code, q.withheld.Count(), log, body)
	}
}

// US-02, REQ-API-001: Trust asks; the person who was asked reads the question once, with the stored options, answers one of them through the messages route, and is then shown the second question and never the
// first again. Another person and another tenant are told there is no such conversation.
func TestEDG02AComposedQuestionReachesThePersonAskedAndGoesWhenItIsAnswered(t *testing.T) {
	a := newEvqWriters(newAnsWorld(t))
	rows := a.source.rows[clzUser] // the same time, so the question is about the account, whose label a card may show
	rows[1]["occurred_at"], rows[1]["account_ref"] = rows[0]["occurred_at"], "acct_00007710"
	a.begin()
	c := a.question(1)
	a.moved("AWAITING_CLARIFICATION")
	log := &bytes.Buffer{}
	q := a.worded(c, log)
	code, body := a.stream(q, clzTenant, clzUser, "")
	if code != http.StatusOK || strings.Count(body, "event: clarification\n") != 1 || !strings.Contains(body, "id: 3\nevent: clarification\n") || !strings.Contains(body, "id: 4\nevent: progress\n") || strings.Contains(body, "event: error") {
		t.Fatalf("status %d; stream\n%s\nlog %s", code, body, log)
	}
	if want := `"expires_at":"` + clzNow.Add(10*time.Minute).Format(time.RFC3339) + `"`; !strings.Contains(body, want) || !strings.Contains(body, `"question":"Which one do you mean?"`) || !strings.Contains(body, `"none_option_id":"`+*c.NoneOptionId+`"`) {
		t.Errorf("the card is not the question with its options' end (%s):\n%s", want, body)
	}
	for _, o := range *c.Options {
		if !strings.Contains(body, `{"option_id":"`+o.OptionId+`","label":"`+o.Label+`"}`) {
			t.Errorf("option %+v is not in\n%s", o, body)
		}
	}
	for _, internal := range []string{c.QuestionKey, string(*c.CandidateSetId), string(c.Slot), "TX0001", "TX0002", a.kind, ansIntent, "dec_", "score", "round"} {
		if strings.Contains(body, internal) {
			t.Errorf("the stream shows %q:\n%s", internal, body)
		}
	}
	sessions := clock.NewManual(apiEpoch)
	built, _, done, err := buildSurfaces(t.Context(), osEnv(sfEventsEnv()), sessions, ids.New(sessions, nil), Components{Records: a.records, eventQuestions: q}, SurfaceSeams{}, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	brief, cancel := context.WithTimeout(t.Context(), time.Second) // the process's own route, which waits between reads until the reader leaves
	defer cancel()
	if _, mounted := a.read(brief, built.Events, clzTenant, clzUser, ""); strings.Count(mounted, "event: clarification\n") != 1 {
		t.Errorf("the composed route:\n%s", mounted)
	}
	if _, again := a.stream(q, clzTenant, clzUser, "3"); strings.Contains(again, "clarification") || !strings.Contains(again, "id: 4\n") {
		t.Errorf("read again after the question:\n%s", again)
	}
	for _, p := range [][2]string{{clzTenant, "usr_bob"}, {"ten_bb", clzUser}} {
		if code, other := a.stream(q, p[0], p[1], ""); code != http.StatusNotFound || strings.Contains(other, "clr_") {
			t.Errorf("%v: %d %s", p, code, other)
		}
	}
	if rec := a.post(c.ClarificationId, *c.NoneOptionId); rec.Code != http.StatusAccepted { // none of these: the subject is still open, so Trust asks again (a choice would settle it, A1969)
		t.Fatalf("the answer: %d %s", rec.Code, rec.Body)
	}
	second := a.lastQuestion()
	if _, after := a.stream(q, clzTenant, clzUser, ""); strings.Contains(after, string(c.ClarificationId)) || !strings.Contains(after, "id: 5\nevent: clarification\n") || !strings.Contains(after, string(second.ClarificationId)) {
		t.Errorf("after the answer:\n%s", after)
	}
	a.clk.Advance(10 * time.Minute)
	if _, late := a.stream(q, clzTenant, clzUser, ""); strings.Contains(late, "clarification") {
		t.Errorf("after the options ended:\n%s", late)
	}
	if q.withheld.Count() != 0 {
		t.Errorf("withheld %d: %s", q.withheld.Count(), log)
	}
}

// PERD 40.1, AGENT-09: a pack with no text for the question Trust asks about candidates: the person is shown no question, nothing internal is sent, and the gap is counted and named by its key. The test
// takes the text out itself, so it holds before and after the wording is in the shipped pack.
func TestEDG02TheShippedPackHasNoTextForAnOptionsQuestionSoNoneIsShown(t *testing.T) {
	a := newEvqWriters(newAnsWorld(t))
	a.begin()
	c := a.question(1)
	log := &bytes.Buffer{}
	set := evqSet(t, packWithoutTexts(t, membersOf(a.pack), c.QuestionKey), "en-NG")
	if _, _, err := templatesFromSets(map[string]packset.Set{clzTenant: set}); err != nil {
		t.Fatalf("the shipped texts are not read: %v", err)
	}
	q := a.questions(set, log)
	code, body := a.stream(q, clzTenant, clzUser, "")
	if code != http.StatusOK || strings.Contains(body, "clarification") || strings.Contains(body, c.QuestionKey) || strings.Count(body, "event: progress") != 2 || strings.Contains(body, "event: error") {
		t.Errorf("status %d; stream\n%s", code, body)
	}
	if q.withheld.Count() != 1 || !strings.Contains(log.String(), "reason=NO_TEXT question_key="+c.QuestionKey+" ") {
		t.Errorf("withheld %d: %s", q.withheld.Count(), log)
	}
}

// A757, INV-14: the shipped pack's slot question has its text and its slot's type, read from the pack at run time.
func TestEDG02TheShippedPacksSlotQuestionHasATextAndAType(t *testing.T) {
	w, err := questionWordsOf(clzTenant, evqSet(t, membersOf(tiVerified(t)), "en-NG"), templatesFromSets)
	if err != nil || len(w.slotTypes) == 0 {
		t.Fatalf("%v, %v", w.slotTypes, err)
	}
	want := map[string]string{} // the type each question's slot has in the pack itself
	var doc struct {
		Nodes []struct {
			Slots []struct {
				Type string `json:"type"`
				Key  string `json:"question_key"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(tiVerified(t).Pack, &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		for _, slot := range n.Slots {
			if slot.Key != "" {
				want[slot.Key] = slot.Type
			}
		}
	}
	if len(want) != len(w.slotTypes) {
		t.Errorf("types of %d questions, the pack asks %d", len(w.slotTypes), len(want))
	}
	for key, kind := range w.slotTypes {
		if text, err := w.texts.Question(w.locale, key); err != nil || !showable(text, maxTextRunes) || kind == "" || string(kind) != want[key] {
			t.Errorf("%s: %q, %s, %v", key, text, kind, err)
		}
	}
}

// INV-16: a tenant's words are its own set's; a set with no locale, no reader, no text or slots that disagree gives none, and the start says so without failing.
func TestEDG02ATenantWithoutUsableWordsHasNone(t *testing.T) {
	slots := func(types ...string) []byte {
		var b strings.Builder
		for i, s := range types {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"slots":[{"name":"a","type":"` + s + `","question_key":"pack.ask.a"},{"name":"b","type":"Resource"}]}`)
		}
		return []byte(`{"intent_nodes":[` + b.String() + `]}`)
	}
	good := map[string][]byte{"pack": slots("TimeRef", "TimeRef"), "explanation:x/en-NG.json": []byte(`{"pack.ask.a": "When?"}`), "explanation:x/en-NG.forbidden.json": []byte(setsForbiddenOne), "limits:x/m.json": []byte(setsLimits)}
	with := func(k, v string) map[string][]byte {
		m := map[string][]byte{}
		for n, raw := range good {
			m[n] = raw
		}
		if delete(m, k); v != "" {
			m[k] = []byte(v)
		}
		return m
	}
	log := &bytes.Buffer{}
	build := func(set packset.Set, read func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)) *eventQuestions {
		log.Reset()
		return newEventQuestions(eventQuestionsIn{Clock: clock.NewManual(clzNow), Sets: map[string]packset.Set{"ten_aa": set}, Texts: read, Logger: slog.New(slog.NewTextHandler(log, nil)), Logins: map[string]*pgxpool.Pool{"ten_aa": nil}})
	}
	q := build(evqSet(t, good, "en-NG"), templatesFromSets)
	if len(q.words) != 1 || q.words["ten_aa"].slotTypes["pack.ask.a"] != contracts.IntentSlotV2SlotTypeTimeRef || log.Len() != 0 || len(q.stored) != 0 {
		t.Fatalf("%+v, log %s", q.words, log)
	}
	for name, q := range map[string]func() *eventQuestions{
		"no locale": func() *eventQuestions { return build(evqSet(t, good, ""), templatesFromSets) },
		"no reader": func() *eventQuestions { return build(evqSet(t, good, "en-NG"), nil) },
		"no text": func() *eventQuestions {
			return build(evqSet(t, with("explanation:x/en-NG.json", ""), "en-NG"), templatesFromSets)
		},
		"slots that differ": func() *eventQuestions {
			return build(evqSet(t, with("pack", string(slots("TimeRef", "Quantity"))), "en-NG"), templatesFromSets)
		},
		"no such type": func() *eventQuestions {
			return build(evqSet(t, with("pack", string(slots("Mood"))), "en-NG"), templatesFromSets)
		},
		"no pack document": func() *eventQuestions { return build(evqSet(t, with("pack", ""), "en-NG"), templatesFromSets) },
	} {
		if got := q(); len(got.words) != 0 || strings.Count(log.String(), "\n") != 1 || strings.Contains(log.String(), "ten_aa") {
			t.Errorf("%s: words %v, log %q", name, got.words, log)
		}
	}
}

// The process composition gives the events feed the questions of the Trust it built.
func TestEDG02TheProcessCompositionGivesTheFeedTheQuestions(t *testing.T) {
	d := twDeps(&loaded{})
	d.TrustAdapters = func(Env, reconstruct.TenantDBs, clock.Clock) (TrustAdapters, error) {
		return fullAdapters(), &UnbuiltAdaptersError{Names: []string{"Candidates"}}
	}
	c, _, closer, err := twBuild(t, twProductionEnv(t), d, &twCalls{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if c.eventQuestions == nil || len(c.eventQuestions.stored) == 0 || len(c.eventQuestions.stored) != len(c.TrustLogins) {
		t.Fatalf("questions %+v over %d logins", c.eventQuestions, len(c.TrustLogins))
	}
	if life, err := c.eventQuestions.optionsLife(t.Context(), "ten_aa", ""); err != nil || life != 10*time.Minute {
		t.Errorf("the options stand %v (%v), want the pack's ten minutes", life, err)
	}
}
