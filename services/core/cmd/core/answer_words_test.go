package main

// AMB-03 (REQ-AMB-005, REQ-AMB-006, US-02, US-11, PUS-02, EC-T06; INV-02, INV-06, INV-12, INV-17's rule for answers): "The one ending 8372" as the answer to "which one?", through the mounted route and the
// Input Gateway (followups_world_test.go says what is real). The question asks by the time; the person answers with the account. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

const (
	wrdFirst  = "The one ending 1746" // TX0001
	wrdSecond = "The one ending 8372" // TX0002
	// wrdTaken is what an answer in words leaves on the Record; the input is recorded first.
	wrdTaken = "INPUT_RECEIVED CLARIFICATION_ANSWERED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED " + resWentOn
)

// packWords gives every node that ranks candidates the filler words; with none, the pack has no such member.
func packWords(t *testing.T, words ...string) func(string) string {
	return func(pack string) string {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal([]byte(pack), &doc); err != nil {
			t.Fatal(err)
		}
		for _, n := range doc["intent_nodes"].([]any) {
			if d, ok := n.(map[string]any)["disambiguation"].(map[string]any); ok {
				if d["answer_words"] = words; len(words) == 0 {
					delete(d, "answer_words")
				}
			}
		}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}

// newWordsWorld is two transactions alike but for their time and account.
func newWordsWorld(t *testing.T, words ...string) (*fupWorld, contracts.ClarificationV1) {
	t.Helper()
	if len(words) == 0 {
		words = []string{"the", "one", "ending"}
	}
	w := newFupWorld(t, packWords(t, words...))
	w.source.rows[clzUser][0]["account_ref"], w.source.rows[clzUser][1]["account_ref"] = "acct_00001746", "acct_00008372"
	return w, w.ask()
}

// tell answers the question in words, by its id.
func (w *fupWorld) tell(tenant, user string, question contracts.CommonV1ClarificationId, text string) *httptest.ResponseRecorder {
	w.t.Helper()
	body, _ := json.Marshal(map[string]string{"request_id": w.nextTurn(), "clarification_id": string(question), "text": text})
	return confPost(w.api, w.token(tenant, user), msgPath, string(body))
}

func (w *fupWorld) compiled() int {
	w.model.mu.Lock()
	defer w.model.mu.Unlock()
	return w.model.asked
}

// settledOn checks that version 2 names the transaction, keeps what the first message said and that nothing was compiled.
func (w *fupWorld) settledOn(name, id string) {
	w.t.Helper()
	got := w.latest()
	if got.Version != 2 || got.Supersedes != ansIntent+"@1" || got.Slot.Status != "RESOLVED" || got.Slot.Ref != w.kind+":"+id || w.compiled() != 0 || w.failed.all() != "" {
		w.t.Errorf("%s: stored %+v, %d compiles, failed %q; want version 2 that names %s with nothing compiled", name, got, w.compiled(), w.failed.all(), id)
	}
	if n := w.count(`SELECT count(*) FROM admitted_intent WHERE intent_id = $1 AND version = 2 AND json -> 'slots' ? 'when'`, ansIntent); n != 1 {
		w.t.Errorf("%s: the time of the first message was lost", name)
	}
	if asked := strings.Join(w.owns.asked, " "); asked != clzTenant+" "+clzUser+" "+w.kind+":"+id {
		w.t.Errorf("%s: ownership asked %q", name, asked)
	}
}

// US-02: a plain message that names one of the offered transactions is the choice of it. It is recorded as an input, nothing is compiled, and the version says which input made it.
func TestAMB03APlainMessageThatNamesOneOptionChoosesIt(t *testing.T) {
	t.Parallel()
	for text, id := range map[string]string{wrdFirst: "TX0001", wrdSecond: "TX0002", "8372": "TX0002", "the ONE ending: 8372.": "TX0002", "the 09:10 one": "TX0002"} {
		w, q := newWordsWorld(t)
		if q.Mode == nil || *q.Mode != contracts.ClarificationV1ModeATTRIBUTE || q.Attribute == nil || *q.Attribute != "occurred_at" {
			t.Fatalf("question %+v; want one by the time", q)
		}
		n := len(w.events())
		if ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), text)); ref != resInv {
			t.Fatalf("%s: conversation %s", text, ref)
		}
		w.idle()
		w.settledOn(text, id)
		if ev := w.since(n); ev != wrdTaken {
			t.Errorf("%s: events %s; want %s", text, ev, wrdTaken)
		}
		if w.count(`SELECT count(*) FROM admitted_intent i JOIN record_event r ON r.object_ref = i.json -> 'source' ->> 'raw_ref' WHERE i.version = 2 AND r.event_type = 'INPUT_RECEIVED' AND r.object_ref LIKE 'req_%'`) != 1 {
			t.Errorf("%s: version 2 does not name the message it was made from", text)
		}
	}
}

// REQ-AMB-005: the same words with the question's id are the same choice, on the answer's own path.
func TestAMB03WordsWithTheQuestionsIDChooseTheOption(t *testing.T) {
	t.Parallel()
	w, q := newWordsWorld(t)
	n := len(w.events())
	if rec := w.tell(clzTenant, clzUser, q.ClarificationId, wrdSecond); rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != `{"schema_version":"1.0","state":"received"}` {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	w.settledOn("by id", "TX0002")
	if ev := w.since(n); ev != strings.TrimPrefix(wrdTaken, "INPUT_RECEIVED ") {
		t.Errorf("events %s", ev)
	}
	n = len(w.events())
	w.refused("the same words again", w.tell(clzTenant, clzUser, q.ClarificationId, wrdSecond), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 2)
	if len(w.events()) != n {
		t.Errorf("a replay wrote %s", w.since(n))
	}
}

// INV-06: words that do not name exactly one offered transaction choose nothing. They are a message like any other (INP-01): the model reads it, and only what it says is saved.
func TestAMB03WordsThatNameNoSingleOptionAreAMessage(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"not the one ending 8372", "the one ending 9999", "the one ending", "the one ending 8372 or 1746", "the 10:30 one ending 8372"} {
		for _, byID := range []bool{false, true} {
			w, q := newWordsWorld(t)
			w.says(func(doc map[string]any) { delete(docSlots(doc), "when") })
			n := len(w.events())
			rec := httptest.NewRecorder()
			if byID {
				rec = w.tell(clzTenant, clzUser, q.ClarificationId, text)
			} else {
				rec = w.write(clzTenant, clzUser, w.nextTurn(), text)
			}
			if ref := w.conversationOf(rec); ref != resInv {
				t.Errorf("%s: conversation %s", text, ref)
			}
			w.idle()
			ev, got := w.since(n), w.latest()
			if w.compiled() != 1 || got.Slot.Ref != "" || got.Slot.Status == "RESOLVED" || strings.Contains(ev, "CLARIFICATION_ANSWERED") || !strings.HasPrefix(ev, "INPUT_RECEIVED") || len(w.owns.asked) != 0 {
				t.Errorf("%s (by id %v): %d compiles, stored %+v, events %s", text, byID, w.compiled(), got, ev)
			}
		}
	}
}

// AGENT-16: with no filler words in the pack only the words of the labels are read.
func TestAMB03APackWithNoFillerWordsReadsOnlyTheLabels(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t, packWords(t))
	w.source.rows[clzUser][1]["account_ref"] = "acct_00008372"
	w.ask()
	w.says(func(doc map[string]any) { delete(docSlots(doc), "when") })
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "that one 8372"))
	w.idle()
	if w.compiled() != 1 || w.latest().Slot.Ref != "" {
		t.Errorf("%d compiles, stored %+v; want a message", w.compiled(), w.latest())
	}
}

// INV-12: another person or tenant finds nothing in words either, and nothing is read or decided for them.
func TestAMB03AnotherPersonsWordsChooseNothing(t *testing.T) {
	t.Parallel()
	w, q := newWordsWorld(t)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"a person by id":  w.tell(clzTenant, "usr_bob", q.ClarificationId, wrdSecond),
		"a person":        w.write(clzTenant, "usr_bob", w.nextTurn(), wrdSecond),
		"a tenant by id":  w.tell("ten_bb", clzUser, q.ClarificationId, wrdSecond),
		"an unknown one":  w.tell(clzTenant, clzUser, "clr_NoSuchOne", wrdSecond),
		"a forged choice": w.tell(clzTenant, "usr_bob", q.ClarificationId, "opt_2"),
	} {
		w.refused(name, rec, http.StatusNotFound, "NOT_FOUND_OR_NOT_AUTHORIZED", 1)
	}
	w.idle()
	if ev := strings.Join(w.events(), " "); strings.Contains(ev, "CLARIFICATION_ANSWERED") || len(w.ev.reads) != 0 || w.state() != "AWAITING_CLARIFICATION" {
		t.Errorf("events %s, %d reads, state %s", ev, len(w.ev.reads), w.state())
	}
}

// PUS-02, REQ-AMB-006: words for options that expired choose nothing. The options are resolved again and the person is asked anew. The same request sent again never answers the new question, which the
// person had not seen; a new message does.
func TestAMB03WordsForExpiredOptionsAskAnew(t *testing.T) {
	t.Parallel()
	for name, after := range map[string]time.Duration{"options": 11 * time.Minute, "dormant": 2 * time.Hour} {
		w, first := newWordsWorld(t)
		w.clk.Advance(after)
		request := w.nextTurn()
		w.conversationOf(w.write(clzTenant, clzUser, request, wrdSecond))
		w.idle()
		next := w.lastQuestion()
		if got := w.latest(); got.Version != 1 || next.ClarificationId == first.ClarificationId || int(*next.CandidateSetVersion) != 2 || w.compiled() != 0 || w.state() != "AWAITING_CLARIFICATION" {
			t.Fatalf("%s: stored %+v, question %+v, state %s, failed %q", name, got, next, w.state(), w.failed.all())
		}
		w.refused(name+": the same request again", w.write(clzTenant, clzUser, request, wrdSecond), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 1)
		w.idle()
		w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), wrdSecond))
		w.idle()
		w.settledOn(name, "TX0002")
	}
	w, q := newWordsWorld(t)
	w.clk.Advance(11 * time.Minute)
	w.refused("by id", w.tell(clzTenant, clzUser, q.ClarificationId, wrdSecond), http.StatusConflict, "STALE_CANDIDATE_SET", 1)
}

// INV-06: when one of the offered transactions is gone, what the person was shown no longer stands and their words choose nothing.
func TestAMB03WordsAfterAnOfferedTransactionWentChooseNothing(t *testing.T) {
	t.Parallel()
	w, _ := newWordsWorld(t)
	w.source.rows[clzUser] = w.source.rows[clzUser][1:]
	w.says(func(doc map[string]any) { delete(docSlots(doc), "when") })
	n := len(w.events())
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), wrdSecond))
	w.idle()
	if w.compiled() != 1 || strings.Contains(w.since(n), "CLARIFICATION_ANSWERED") {
		t.Errorf("%d compiles, events %s", w.compiled(), w.since(n))
	}
}

// REQ-INP-003, REQ-STM-001: of two answers sent at once, by message, by id or by option, one is saved, and the other never becomes a version over it.
func TestAMB03TwoAnswersInWordsAtOnceSaveOne(t *testing.T) {
	t.Parallel()
	w, q := newWordsWorld(t)
	first, second, third := w.nextTurn(), w.nextTurn(), w.nextTurn()
	codes := make([]int, 3)
	var wg sync.WaitGroup
	for i, send := range []func() int{
		func() int { return w.write(clzTenant, clzUser, first, wrdFirst).Code },
		func() int { return w.write(clzTenant, clzUser, second, wrdSecond).Code },
		func() int { return w.postAs(clzTenant, clzUser, third, string(q.ClarificationId), "opt_1").Code },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = send()
		}()
	}
	wg.Wait()
	w.idle()
	taken := 0
	for _, code := range codes {
		if code == http.StatusAccepted {
			taken++
		} else if code != http.StatusConflict && code != http.StatusServiceUnavailable { // it went on without this one, or it is being evaluated at this moment
			t.Errorf("statuses %v; want one taken and the others refused", codes)
		}
	}
	answers := strings.Count(strings.Join(w.events(), " "), "CLARIFICATION_ANSWERED")
	if w.count(`SELECT count(*) FROM admitted_intent WHERE intent_id = $1 AND version = 2`, ansIntent) != 1 || answers != 1 || w.decidedOn(2) != 1 || taken != 1 {
		t.Errorf("%d answers, %d decisions on version 2, statuses %v, failed %q", answers, w.decidedOn(2), codes, w.failed.all())
	}
}

// wrdStops is a runner that stops before its first move, once.
type wrdStops struct {
	followRunner
	mu   sync.Mutex
	done bool
}

func (r *wrdStops) ContinueAfterAnswer(ctx context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, ref string) (orchestrator.Result, error) {
	r.mu.Lock()
	first := !r.done
	r.done = true
	r.mu.Unlock()
	if first {
		return orchestrator.Result{}, errors.New("synthetic: the process stopped")
	}
	return r.followRunner.ContinueAfterAnswer(ctx, s, t, inv, ref)
}

// A806, EC-E16: the answer was saved and the process stopped before it ran. Another message does not get in between; the same request sent again runs it, once, and answers nothing twice.
func TestAMB03AMessageSentAgainAfterACrashOnlyRunsTheSavedAnswer(t *testing.T) {
	t.Parallel()
	w, _ := newWordsWorld(t)
	w.starter.follow.runner = &wrdStops{followRunner: w.starter.follow.runner}
	request := w.nextTurn()
	w.conversationOf(w.write(clzTenant, clzUser, request, wrdSecond))
	w.idle()
	if got := w.latest(); got.Version != 2 || w.state() != "AWAITING_CLARIFICATION" || !strings.Contains(w.failed.all(), "stopped") {
		t.Fatalf("stored %+v, state %s, failed %q", got, w.state(), w.failed.all())
	}
	w.refused("another message", w.write(clzTenant, clzUser, w.nextTurn(), wrdFirst), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 2)
	w.refused("a message that names no option", w.write(clzTenant, clzUser, w.nextTurn(), "Is anybody there?"), http.StatusConflict, "IDEMPOTENCY_CONFLICT", 2)
	w.idle()
	n := len(w.events())
	w.conversationOf(w.write(clzTenant, clzUser, request, wrdSecond))
	w.idle()
	if ev := w.since(n); !strings.HasSuffix(ev, "INVESTIGATION_STATE_CHANGED "+resWentOn) || strings.Contains(ev, "CLARIFICATION_ANSWERED") || w.latest().Version != 2 || w.decidedOn(2) != 1 {
		t.Errorf("events %s, stored %+v, %d decisions", ev, w.latest(), w.decidedOn(2))
	}
	n = len(w.events())
	w.conversationOf(w.write(clzTenant, clzUser, request, wrdSecond))
	w.idle()
	if ev := w.since(n); strings.Contains(ev, "DECISION_MADE") || strings.Contains(ev, "INTENT_ADMITTED") {
		t.Errorf("a finished answer ran again: %s", ev)
	}
}

// later is a session of the person made after the first one.
func (w *fupWorld) later(user string) string {
	c := edgetest.Good(apiEpoch, session.RoleEndUser)
	c.Aud, c.Tenant, c.Sub, c.Iat = apiAud, clzTenant, user, apiEpoch.Unix()-30
	return "Bearer " + w.iss.Token(apiKid, c)
}

// US-11, EC-T06, REQ-AMB-006: the person comes back in another session and answers. The resume is on the Record in the answer's own transaction, before it, and all evidence of the decision is read after
// it. The session that asked leaves none (the tests above).
func TestAMB03AnAnswerFromAnotherSessionRecordsTheResume(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]func(q contracts.ClarificationV1) map[string]string{
		"a plain message": func(contracts.ClarificationV1) map[string]string { return map[string]string{"text": wrdSecond} },
		"words by id": func(q contracts.ClarificationV1) map[string]string {
			return map[string]string{"text": wrdSecond, "clarification_id": string(q.ClarificationId)}
		},
		"an option": func(q contracts.ClarificationV1) map[string]string {
			at := 0
			if !strings.Contains((*q.Options)[0].Label, "09:10") {
				at = 1
			}
			return map[string]string{"option_id": (*q.Options)[at].OptionId, "clarification_id": string(q.ClarificationId)}
		},
	} {
		w, q := newWordsWorld(t)
		n, before := len(w.events()), len(w.ev.reads)
		msg := body(q)
		msg["request_id"] = w.nextTurn()
		raw, _ := json.Marshal(msg)
		if rec := confPost(w.api, w.later(clzUser), msgPath, string(raw)); rec.Code != http.StatusAccepted {
			t.Fatalf("%s: status %d body %s", name, rec.Code, rec.Body.String())
		}
		w.idle()
		want := "INVESTIGATION_RESUMED " + strings.TrimPrefix(wrdTaken, "INPUT_RECEIVED ")
		if ev := strings.TrimPrefix(w.since(n), "INPUT_RECEIVED "); ev != want {
			t.Errorf("%s: events %s; want %s", name, ev, want)
		}
		w.settledOn(name, "TX0002")
		w.evidenceAfter(before)
		if w.count(`SELECT count(*) FROM record_event WHERE event_type = 'INVESTIGATION_RESUMED' AND object_ref = $1 AND payload = jsonb_build_object('prior_intent_id', $1::text, 'prior_version', 1) AND actor LIKE '%:' || $2`, ansIntent, clzUser) != 1 {
			t.Errorf("%s: the resume does not name the version and the person", name)
		}
	}
}
