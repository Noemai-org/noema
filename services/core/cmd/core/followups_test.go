package main

// INP-01 (A1973; REQ-INP-004, REQ-INT-004, US-11, PUS-08, EC-C01, EC-C03; INV-03, INV-06, INV-07, INV-12): a plain message on a conversation that already exists, through the mounted route.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const fupText = "No, I made a mistake, it was the other one"

// fupOther is the follow-up of PUS-08 as the model proposes it: the other transaction of the person, of the other amount.
func fupOther(kind string) func(map[string]any) {
	return fupNames(kind+":TX0002", 500_000)
}

// fupNames is a proposal that names the reference and its amount.
func fupNames(ref string, minor int) func(map[string]any) {
	return func(doc map[string]any) {
		docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": ref, "surface_form": "that one", "confidence": 9900}
		docSlots(doc)["amount"] = map[string]any{"type": "Quantity", "value": minor, "unit": packUnit, "surface_form": "that much"}
		doc["ambiguity_flags"] = []any{}
	}
}

// PUS-08's shape on a question: the person writes instead of choosing. The message is recorded in the same conversation, makes the next version, and Trust decides on that version alone.
func TestINP01AFollowUpMakesTheNextVersionAndIsDecidedOnItAlone(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.ask()
	w.apart()
	w.says(fupOther(w.kind))
	n := len(w.events())
	if ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), fupText)); ref != resInv {
		t.Fatalf("conversation %s; want the same one", ref)
	}
	w.idle()
	ev := w.since(n)
	got := w.latest()
	if got.Version != 2 || got.Supersedes != ansIntent+"@1" || got.Slot.Ref != w.kind+":TX0002" || w.failed.all() != "" {
		t.Fatalf("stored %+v, events %s, failed %q; want version 2 over version 1", got, ev, w.failed.all())
	}
	if !strings.HasPrefix(ev, "INPUT_RECEIVED INVESTIGATION_STATE_CHANGED INVESTIGATION_RESUMED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED EVIDENCE_READ") || strings.Count(ev, "DECISION_MADE") != 1 {
		t.Errorf("events %s", ev)
	}
	if w.decidedOn(1) != 1 || w.decidedOn(2) != 1 { // the question was decided on version 1, and nothing since
		t.Errorf("%d decisions on version 1 and %d on version 2; want one on each", w.decidedOn(1), w.decidedOn(2))
	}
	if strings.Join(w.owns.asked, " ") != clzTenant+" "+clzUser+" "+w.kind+":TX0002" {
		t.Errorf("ownership asked %v; want the transaction of version 2 alone", w.owns.asked)
	}
	if len(w.links()) != 0 {
		t.Errorf("links %v; want none", w.links())
	}
}

// decidedOn is how many decisions the version has.
func (w *fupWorld) decidedOn(version int) int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM decision_record d JOIN admitted_intent i ON i.intent_hash = d.intent_hash AND i.tenant_id = d.tenant_id WHERE i.intent_id = $1 AND i.version = $2`, ansIntent, version)
}

// apart gives the two transactions different amounts, so that a message can name one of them. The question before it was asked over two alike.
func (w *fupWorld) apart() { w.source.rows[clzUser][1]["amount_minor"] = 500_000 }

// standing has the investigation wait for the person's confirmation of a decision on TX0001, as US-01 leaves it.
func (w *fupWorld) standing() {
	w.t.Helper()
	w.ask()
	w.apart()
	w.says(fupNames(w.kind+":TX0001", 2_000_000))
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "the first one"))
	w.idle()
	w.owns.asked = nil
	w.put("AWAITING_CONFIRMATION")
}

// put sets the state of the row as the administrator: the states a write reaches need the whole write path, which these tests do not run.
func (w *fupWorld) put(state string) {
	w.t.Helper()
	tx, err := w.admin.Begin(clzCtx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, q := range []string{`SET LOCAL session_replication_role = replica`, // the table's own guards ask for the events of a whole write path
		`UPDATE investigation SET state = '` + state + `', state_version = state_version + 1 WHERE investigation_id = '` + resInv + `'`} {
		if _, err := tx.Exec(clzCtx(w.t), q); err != nil {
			w.t.Fatal(err)
		}
	}
	if err := tx.Commit(clzCtx(w.t)); err != nil {
		w.t.Fatal(err)
	}
}

// PUS-08, EC-C01: "No, I made a mistake, it was B not A" against a decision that waits for a confirmation. The contradiction makes the new version, Trust ranks and checks the new target, and the
// flag alone does not send the person away.
func TestINP01PUS08AContradictionIsReresolvedAndDecidedOnTheLatestVersion(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.standing()
	w.says(fupOther(w.kind))
	n := len(w.events())
	if ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), fupText)); ref != resInv {
		t.Fatalf("conversation %s; want the same one", ref)
	}
	w.idle()
	ev := w.since(n)
	var flags string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT json ->> 'ambiguity_flags' FROM admitted_intent WHERE intent_id = $1 AND version = 3`, ansIntent).Scan(&flags); err != nil {
		t.Fatalf("version 3: %v; events %s, failed %q", err, ev, w.failed.all())
	}
	if flags != `["CONTRADICTS_PRIOR_TURN"]` || !strings.Contains(ev, "CANDIDATES_RESOLVED DECISION_MADE") || w.decidedOn(3) != 1 || strings.Join(w.owns.asked, " ") != clzTenant+" "+clzUser+" "+w.kind+":TX0002" {
		t.Errorf("flags %s, %d decisions on version 3, ownership asked %v, events %s, failed %q", flags, w.decidedOn(3), w.owns.asked, ev, w.failed.all())
	}
}

// EC-C03, INV-07: a write that was sent is not changed by a message, and an ended investigation is not opened again. The message starts a new investigation whose input names the old one.
func TestINP01AFollowUpAfterAWriteOrTheEndOpensALinkedInvestigation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		set  func(w *fupWorld)
	}{
		{"a grant was spent", func(w *fupWorld) { w.put("WAITING"); w.append("GRANT_SPENT", "grt_synth01", nil) }},
		{"a write is out", func(w *fupWorld) { w.put("EXECUTING") }},
		{"the outcome is not known", func(w *fupWorld) { w.put("BLOCKED_UNKNOWN") }},
		{"being handed off", func(w *fupWorld) { w.put("ESCALATING") }},
		{"handed off", func(w *fupWorld) { w.put("ESCALATED") }},
		{"expired", func(w *fupWorld) { w.put("EXPIRED") }},
		{"refused", func(w *fupWorld) { w.put("REJECTED") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newFupWorld(t)
			w.ask()
			tc.set(w)
			state, version := w.state(), w.count(`SELECT state_version FROM investigation WHERE investigation_id = $1`, resInv)
			ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "it still has not arrived"))
			w.idle()
			if ref == resInv || strings.Join(w.links(), " ") != resInv {
				t.Errorf("conversation %s, links %v; want a new one that names %s", ref, w.links(), resInv)
			}
			if w.state() != state || w.count(`SELECT state_version FROM investigation WHERE investigation_id = $1`, resInv) != version || w.latest().Version != 1 {
				t.Errorf("the old investigation moved: %s to %s, intent version %d", state, w.state(), w.latest().Version)
			}
			if w.count(`SELECT count(*) FROM investigation WHERE investigation_id = $1 AND state <> 'RECEIVED' AND principal_ref = $2`, ref, clzUser) != 1 {
				t.Errorf("the new investigation %s did not run: %s", ref, w.failed.all())
			}
		})
	}
}

// AMB-05, US-11: a message after the thirty minutes resumes the investigation, and one after the pack's expiry opens a linked one, even when no timer ran.
func TestINP01AFollowUpAfterTheLapses(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.ask()
	w.says(fupOther(w.kind))
	w.clk.Advance(time.Hour)
	n := len(w.events())
	if ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), fupText)); ref != resInv {
		t.Fatalf("conversation %s", ref)
	}
	w.idle()
	if ev := w.since(n); w.latest().Version != 2 || !strings.HasPrefix(ev, "CLARIFICATION_EXPIRED INVESTIGATION_STATE_CHANGED INPUT_RECEIVED INVESTIGATION_RESUMED INVESTIGATION_STATE_CHANGED") {
		t.Errorf("events %s, version %d, failed %q", ev, w.latest().Version, w.failed.all())
	}

	w = newFupWorld(t)
	w.ask()
	w.clk.Advance(73 * time.Hour)
	if ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), fupText)); ref == resInv || strings.Join(w.links(), " ") != resInv || w.state() != "EXPIRED" {
		t.Errorf("conversation %s, links %v, state %s", ref, w.links(), w.state())
	}
	w.idle()
}

// INV-12, REQ-INP-004: another person's conversation, another tenant's, one that never was and one of no form get one answer, and no input is recorded.
func TestINP01AFollowUpOnSomeoneElsesConversationIsNotFound(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.ask()
	n := len(w.events())
	bodies := map[string]string{}
	bodies["another person"] = w.notFound(w.write(clzTenant, "usr_77412", w.nextTurn(), fupText).Result())
	bodies["another tenant"] = w.notFound(w.write("ten_bb", clzUser, w.nextTurn(), fupText).Result())
	unknown := strings.Replace(msgPath, resInv, "inv_01ARZ3NDEKTSV4RRFFQ69G5FAA", 1)
	bodies["unknown"] = w.notFound(confPost(w.api, w.token(clzTenant, clzUser), unknown, `{"request_id":"`+w.nextTurn()+`","text":"x"}`).Result())
	bodies["no form"] = w.notFound(confPost(w.api, w.token(clzTenant, clzUser), "/v1/conversations/anything/messages", `{"request_id":"`+w.nextTurn()+`","text":"x"}`).Result())
	for name, b := range bodies {
		if b != bodies["unknown"] {
			t.Errorf("%s: %s; want the one answer %s", name, b, bodies["unknown"])
		}
	}
	if ev := w.since(n); ev != "SECURITY_EVENT" || w.latest().Version != 1 || w.state() != "AWAITING_CLARIFICATION" {
		t.Errorf("events %s, version %d, state %s; want the security event of the other person alone", ev, w.latest().Version, w.state())
	}
}

// REQ-INP-003: the same request again is the same answer and no second version.
func TestINP01AFollowUpSentAgainRunsOnce(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.ask()
	w.says(fupOther(w.kind))
	turn := w.nextTurn()
	for i := 0; i < 3; i++ {
		if ref := w.conversationOf(w.write(clzTenant, clzUser, turn, fupText)); ref != resInv {
			t.Fatalf("delivery %d: conversation %s", i, ref)
		}
		w.idle()
	}
	if w.latest().Version != 2 || w.model.asked != 1 || w.count(`SELECT count(*) FROM record_event WHERE event_type = 'INPUT_DEDUPLICATED'`) != 2 {
		t.Errorf("version %d, the model was asked %d times; want version 2, once", w.latest().Version, w.model.asked)
	}
	if rec := w.write(clzTenant, clzUser, turn, "something else"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "REQUEST_ID_REUSED") {
		t.Errorf("the id with another text: %d %s", rec.Code, rec.Body.String())
	}
}

// REQ-STM-001: messages and an answer at the same moment: exactly one is taken, and nothing is evaluated twice.
func TestINP01TwoFollowUpsAndAnAnswerAtOnceMakeOneVersion(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	q := w.ask()
	w.says(fupNames(w.kind+":TX0002", 2_000_000)) // like the other one, so an evaluation of the message asks again
	hold := make(chan struct{})
	w.model.hold = hold
	turns := []string{w.nextTurn(), w.nextTurn(), w.nextTurn()}
	codes := make([]int, 3)
	var wg sync.WaitGroup
	for i := range turns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i == 2 {
				codes[i] = w.postAs(clzTenant, clzUser, turns[i], string(q.ClarificationId), "opt_1").Code
				return
			}
			codes[i] = w.write(clzTenant, clzUser, turns[i], fupText).Code
		}()
	}
	wg.Wait()
	close(hold)
	w.idle()
	taken := 0
	for _, c := range codes {
		if c == http.StatusAccepted {
			taken++
		} else if c != http.StatusServiceUnavailable && c != http.StatusConflict {
			t.Errorf("status %d; want 202, 409 or 503", c)
		}
	}
	// An answer may be saved a moment before a message takes the investigation: the message is then the next version, over the answer's, and the answer's sender is told to try again.
	last := w.latest().Version
	if taken != 1 || last > 3 || w.decidedOn(last) != 1 || (w.state() != "REJECTED" && w.state() != "AWAITING_CLARIFICATION") {
		t.Errorf("statuses %v, version %d, %d decisions on it; want one taken and one decision on the latest version (state %s, failed %q)", codes, last, w.decidedOn(last), w.state(), w.failed.all())
	}
}

// A run in progress is not disturbed: the message is refused before it is recorded, and the same request works once the run has ended.
func TestINP01AFollowUpDuringARunIsRefusedAndMayBeSentAgain(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.ask()
	w.move("AWAITING_CLARIFICATION", "INTERPRETING", 3)
	n, turn := len(w.events()), w.nextTurn()
	if rec := w.write(clzTenant, clzUser, turn, fupText); rec.Code != http.StatusServiceUnavailable || w.since(n) != "" {
		t.Fatalf("status %d, events %s; want 503 and nothing recorded", rec.Code, w.since(n))
	}
	w.move("INTERPRETING", "EVALUATING", 4)
	w.move("EVALUATING", "AWAITING_CLARIFICATION", 5)
	if ref := w.conversationOf(w.write(clzTenant, clzUser, turn, fupText)); ref != resInv {
		t.Errorf("conversation %s", ref)
	}
	w.idle()
}

// REQ-API-001: a message carries text or an option, never both, never neither.
func TestINP01AMessageIsTextOrAnOption(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	q := string(w.ask().ClarificationId)
	n := len(w.events())
	for name, body := range map[string]string{
		"both":                   `"clarification_id":"` + q + `","option_id":"opt_1","text":"x"`,
		"both, no question":      `"option_id":"opt_1","text":"x"`,
		"an option, no question": `"option_id":"opt_1"`,
		"neither":                `"locale_hint":"en-NG"`,
		"empty":                  `"text":""`,
	} {
		if rec := confPost(w.api, w.token(clzTenant, clzUser), msgPath, `{"request_id":"`+w.nextTurn()+`",`+body+`}`); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s; want 400", name, rec.Code, rec.Body.String())
		}
	}
	if w.since(n) != "" {
		t.Errorf("events %s", w.since(n))
	}
}

// notFound is the body of a not-found answer without its correlation id.
func (w *fupWorld) notFound(res *http.Response) string {
	w.t.Helper()
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		w.t.Errorf("status %d %s; want 404", res.StatusCode, raw)
	}
	return corrMember.ReplaceAllString(string(raw), "")
}

var corrMember = regexp.MustCompile(`"correlation_id":"[^"]*"`)

// partQuestion has the person write a message without its time, or one that was not heard well, and gives the question the pack asks about the time.
func (w *fupWorld) partQuestion(change func(doc map[string]any)) contracts.ClarificationV1 {
	w.t.Helper()
	w.ask()
	w.apart()
	w.says(change)
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "it did not arrive"))
	w.idle()
	q := w.lastQuestion()
	if w.state() != "AWAITING_CLARIFICATION" || q.Slot != "when" || q.Mode == nil || *q.Mode != contracts.ClarificationV1ModeSLOT {
		w.t.Fatalf("state %s, question %+v, failed %q; want the pack's question about the time", w.state(), q, w.failed.all())
	}
	return q
}

func (w *fupWorld) reply(user, request string, q contracts.ClarificationV1, text string) *httptest.ResponseRecorder {
	w.t.Helper()
	body, _ := json.Marshal(map[string]string{"request_id": request, "clarification_id": string(q.ClarificationId), "text": text})
	return confPost(w.api, w.token(clzTenant, user), msgPath, string(body))
}

func fupTimeless(doc map[string]any) {
	delete(docSlots(doc), "when")
	docSlots(doc)["amount"] = map[string]any{"type": "Quantity", "value": 500_000, "unit": packUnit, "surface_form": "that much"}
}

// A1971, A563, REQ-AMB-001: "When did it happen?" answered in words. Only the asked part is taken from the text; the rest of what was said stays, the version answers the question on the Record, and a
// second answer is refused.
func TestINP01ATextAnswersTheQuestionAboutAMissingPart(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	q := w.partQuestion(fupTimeless)
	w.says(func(doc map[string]any) { // the model proposes more than was asked: none of it is taken
		docSlots(doc)["amount"] = map[string]any{"type": "Quantity", "value": 99, "unit": packUnit, "surface_form": "99"}
	})
	n, turn := len(w.events()), w.nextTurn()
	if rec := w.reply("usr_77412", w.nextTurn(), q, "this morning"); rec.Code != http.StatusNotFound || w.since(n) != "" {
		t.Fatalf("another person: %d %s, events %s", rec.Code, rec.Body.String(), w.since(n))
	}
	if rec := w.reply(clzUser, turn, q, "this morning"); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d %s, events %s", rec.Code, rec.Body.String(), w.since(n))
	}
	var amount, when string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT json #>> '{slots,amount,value}', json #>> '{slots,when,surface_form}' FROM admitted_intent WHERE intent_id = $1 AND version = 3`, ansIntent).Scan(&amount, &when); err != nil {
		t.Fatalf("version 3: %v; events %s", err, w.since(n))
	}
	if ev := w.since(n); amount != "500000" || when != "this morning" || !strings.HasPrefix(ev, "CLARIFICATION_ANSWERED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED") || w.decidedOn(3) != 1 {
		t.Errorf("amount %s, time %q, %d decisions, events %s", amount, when, w.decidedOn(3), ev)
	}
	if rec := w.reply(clzUser, w.nextTurn(), q, "yesterday"); rec.Code != http.StatusConflict || w.latest().Version != 3 {
		t.Errorf("a second answer: %d %s, version %d", rec.Code, rec.Body.String(), w.latest().Version)
	}
}

// A text that gives no value for the part is refused, nothing is saved and the question stays open.
func TestINP01ATextWithoutTheAskedPartIsRefusedAndTheQuestionStays(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	q := w.partQuestion(fupTimeless)
	n := len(w.events())
	if rec := w.reply(clzUser, w.nextTurn(), q, "no idea"); rec.Code != http.StatusBadRequest || w.since(n) != "" || w.state() != "AWAITING_CLARIFICATION" {
		t.Errorf("status %d %s, events %s, state %s", rec.Code, rec.Body.String(), w.since(n), w.state())
	}
}

// A1970: a question about something that was heard badly is about a value the intent holds. The words typed for it change what was said, so they are the next message, compiled alone and as typed text.
func TestINP01TheTypedAnswerToWhatWasNotHeardWellIsTheNextMessage(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	q := w.partQuestion(func(doc map[string]any) { doc["ambiguity_flags"] = []any{"KEY_SLOT_LOW_ASR_CONFIDENCE"} })
	w.says(fupOther(w.kind))
	if ref := w.conversationOf(w.reply(clzUser, w.nextTurn(), q, "the transfer of 5,000 this morning")); ref != resInv {
		t.Fatalf("conversation %s", ref)
	}
	w.idle()
	if w.latest().Version != 3 || w.decidedOn(3) != 1 || w.state() != "REJECTED" {
		t.Errorf("version %d, state %s, failed %q", w.latest().Version, w.state(), w.failed.all())
	}
}
