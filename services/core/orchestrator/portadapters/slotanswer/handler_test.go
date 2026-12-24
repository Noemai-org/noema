package slotanswer_test

// AMB-03 (A563, A586, A591, A743, A786; REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09): the SLOT answer handler behind EL's conversation route. It finds the question by its id for the
// session's tenant and principal, refuses an expired, answered, non-SLOT or foreign one before it asks the Interpreter anything, builds v(N+1) with the core's own SupersedeWithSlot, has the gate
// admit it, saves it and re-runs Trust. The text is untrusted data. The fakes record the order of the calls. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/understanding"
)

var session = understanding.Session{PrincipalID: "usr_88213", TenantID: "ten_demo", AuthnRef: "ses_7a1b", PrincipalType: "end_user", AssertedBy: "enterprise_idp"}

const corr = "corr_4c21f9"

var now = time.Date(2026, 10, 1, 9, 50, 0, 0, time.UTC)

type testPack struct{}

func (testPack) Ref() (string, string) { return "fin", "1.0.0" }
func (testPack) Node(id string) (understanding.Node, bool) {
	if id == "fin.payments.exception.investigate" {
		return understanding.Node{Slots: map[string]string{"transaction": "Resource", "amount": "Quantity", "counterparty": "Party", "when": "TimeRef", "question_type": "Reference"},
			Outcomes: map[string]bool{"fin.outcome.explained": true, "fin.outcome.escalated": true}}, true
	}
	return understanding.Node{}, false
}

func base() map[string]any {
	return map[string]any{
		"schema_version": "3.0", "intent_id": "int_01J9X3", "version": 1, "supersedes": nil, "tenant_id": "ten_demo", "correlation_id": corr,
		"created_at": "2026-10-01T09:47:03Z",
		"principal":  map[string]any{"principal_id": "usr_88213", "principal_type": "unset", "authn_ref": "ses_7a1b", "asserted_by": "unset"},
		"source":     map[string]any{"mode": "MODE_1", "channel": "text", "locale_detected": []any{"en-NG"}, "asr_confidence": nil, "raw_ref": "raw_01J9X3"},
		"pack":       map[string]any{"pack_id": "fin", "pack_version": "1.0.0"}, "intent_node": "fin.payments.exception.investigate",
		"slots": map[string]any{
			"transaction":   map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": "fin.transaction:TX88213"},
			"amount":        map[string]any{"type": "Quantity", "value": 2000000, "unit": "NGN"},
			"counterparty":  map[string]any{"type": "Party", "surface_form": "Ade"},
			"question_type": map[string]any{"type": "Reference", "value": "WHERE_IS_MY_MONEY"},
		},
		"ambiguity_flags": []any{"MISSING_WHEN"}, "desired_outcome_refs": []any{"fin.outcome.explained"}, "status": "VALIDATED",
		"sig": map[string]any{"key_id": "unsigned", "value": "unsigned"},
	}
}

func gate(t *testing.T) *understanding.Gate {
	t.Helper()
	g, err := understanding.NewGate(64<<10, testPack{})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func prior(t *testing.T) slotanswer.Prior {
	t.Helper()
	b, err := json.Marshal(base())
	if err != nil {
		t.Fatal(err)
	}
	adm, err := gate(t).Admit(b, session, corr)
	if err != nil {
		t.Fatal(err)
	}
	return slotanswer.Prior{Intent: adm.Intent, IntentNode: "fin.payments.exception.investigate", SubjectRef: "fin.transaction:TX88213", Epoch: 1}
}

var whenValue = json.RawMessage(`{"type":"TimeRef","surface_form":"last friday","window":["2026-09-25T00:00:00Z","2026-09-25T23:59:59Z"]}`)

type rig struct {
	calls    []string
	ask      trustpg2.Asked
	found    bool
	askErr   error
	prior    slotanswer.Prior
	value    json.RawMessage
	valErr   error
	saveErr  error
	intake   string
	intErr   error
	saved    understanding.AdmittedIntent
	savedFor string // the clarification id the version was saved with
	text     string
}

func newRig(t *testing.T) *rig {
	p := prior(t)
	return &rig{ask: trustpg2.Asked{ClarificationID: "clr_01ABC", DecisionID: "dec_01", CorrelationID: corr, IntentID: "int_01J9X3", IntentHash: p.Intent.Hash(), Slot: "when",
		Mode: "SLOT", QuestionKey: "fin.q.when_was_it", Round: 1, ExpiresAt: now.Add(5 * time.Minute)}, found: true, prior: p, value: whenValue, intake: "ESCALATE"}
}

func (r *rig) ByID(_ context.Context, tenantID, id string) (trustpg2.Asked, bool, error) {
	r.calls = append(r.calls, "question:"+tenantID+":"+id)
	return r.ask, r.found, r.askErr
}
func (r *rig) SlotValue(_ context.Context, s understanding.Session, slot, text string) (json.RawMessage, error) {
	r.calls = append(r.calls, "interpret:"+slot)
	r.text = text
	return r.value, r.valErr
}
func (r *rig) Latest(_ context.Context, s understanding.Session, intentID string) (slotanswer.Prior, bool, error) {
	r.calls = append(r.calls, "latest:"+s.TenantID+":"+intentID)
	return r.prior, true, nil
}
func (r *rig) SaveNext(_ context.Context, _ understanding.Session, _ slotanswer.Prior, next understanding.AdmittedIntent, clarificationID string) error {
	r.calls = append(r.calls, "save")
	r.savedFor = clarificationID
	r.saved = next
	return r.saveErr
}
func (r *rig) Reevaluate(_ context.Context, _ understanding.Session, ref string) (string, error) {
	r.calls = append(r.calls, "reevaluate:"+ref)
	return r.intake, r.intErr
}
func (r *rig) Now() time.Time { return now }

func (r *rig) handler(t *testing.T) slotanswer.Handler {
	return slotanswer.Handler{Questions: r, Interpreter: r, Intents: r, Gate: gate(t), Intake: r, Clock: r, MaxTextBytes: 280}
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return c
}

func (r *rig) called(prefix string) bool {
	for _, c := range r.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func TestAnAnswerBecomesTheNextVersionIsSavedAndTrustRunsAgain(t *testing.T) { // A743
	r := newRig(t)
	res, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday")
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	want := []string{"question:ten_demo:clr_01ABC", "latest:ten_demo:int_01J9X3", "interpret:when", "save", "reevaluate:int_01J9X3@2"}
	if strings.Join(r.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %v, want %v (the question, the intent, the interpreter, the save, Trust: in that order)", r.calls, want)
	}
	o := r.saved.Object()
	if o.Version != 2 || o.Supersedes == nil || string(*o.Supersedes) != "int_01J9X3@1" || res.IntentRef != "int_01J9X3@2" || res.Outcome != "ESCALATE" {
		t.Errorf("saved version %d supersedes %v, result %+v; want v2 superseding int_01J9X3@1", o.Version, o.Supersedes, res)
	}
	if _, ok := o.Slots["when"]; !ok || o.Principal.PrincipalId != "usr_88213" {
		t.Errorf("the saved intent lacks the answered slot or the session's principal: %+v", o.Slots)
	}
	if r.text != "last friday" {
		t.Errorf("the interpreter was given %q; want the text as the customer wrote it", r.text)
	}
}

func TestWhatIsRefusedBeforeTheInterpreterIsAsked(t *testing.T) { // A591: expired, foreign, not a SLOT question, answered already
	for name, c := range map[string]struct {
		mut  func(*rig)
		want error
	}{
		"an expired question":         {func(r *rig) { r.ask.ExpiresAt = now }, slotanswer.ErrExpired},
		"an unknown question":         {func(r *rig) { r.found = false }, slotanswer.ErrNotFound},
		"another principal's":         {func(r *rig) { r.prior.Intent = otherPrincipal(t); r.ask.IntentHash = r.prior.Intent.Hash() }, slotanswer.ErrNotFound},
		"an OPTIONS question":         {func(r *rig) { r.ask.Mode = "OPTIONS" }, slotanswer.ErrNotSlotQuestion},
		"a question already answered": {func(r *rig) { r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64) }, slotanswer.ErrSuperseded},
	} {
		r := newRig(t)
		c.mut(r)
		if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v; want %v", name, err, c.want)
		}
		if r.called("interpret") || r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: calls %v; the interpreter, the store and Trust must not be reached", name, r.calls)
		}
	}
}

func otherPrincipal(t *testing.T) understanding.AdmittedIntent {
	t.Helper()
	m := base()
	m["principal"] = map[string]any{"principal_id": "usr_99999", "principal_type": "unset", "authn_ref": "ses_7a1b", "asserted_by": "unset"}
	b, _ := json.Marshal(m)
	other := understanding.Session{PrincipalID: "usr_99999", TenantID: "ten_demo", AuthnRef: "ses_7a1b", PrincipalType: "end_user", AssertedBy: "enterprise_idp"}
	adm, err := gate(t).Admit(b, other, corr)
	if err != nil {
		t.Fatal(err)
	}
	return adm.Intent
}

func TestAnAnswerTheGateDoesNotAdmitOrTheInterpreterCannotGiveSavesNothing(t *testing.T) {
	for name, mut := range map[string]func(*rig){
		"a value of the wrong type":     func(r *rig) { r.value = json.RawMessage(`{"type":"Quantity","value":1,"unit":"NGN"}`) },
		"an interpreter failure":        func(r *rig) { r.valErr = errors.New("synthetic") },
		"a slot the intent holds":       func(r *rig) { r.ask.Slot = "amount" },
		"a value that is not an object": func(r *rig) { r.value = json.RawMessage(`"last friday"`) },
	} {
		r := newRig(t)
		mut(r)
		if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); err == nil {
			t.Errorf("%s: no error", name)
		}
		if r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: calls %v; nothing may be saved and Trust must not run", name, r.calls)
		}
	}
}

func TestASaveThatFailsDoesNotRunTrustAndABadRequestReachesNothing(t *testing.T) {
	r := newRig(t)
	r.saveErr = errors.New("synthetic")
	if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); err == nil || r.called("reevaluate") {
		t.Errorf("a failed save: %v, calls %v; want an error and no re-evaluation", err, r.calls)
	}
	for name, c := range map[string]struct {
		s    understanding.Session
		id   string
		text string
	}{
		"an empty answer":   {session, "clr_01ABC", "  "},
		"a too long answer": {session, "clr_01ABC", strings.Repeat("x", 281)},
		"a bad id":          {session, "not-an-id", "last friday"},
		"a bad session":     {understanding.Session{}, "clr_01ABC", "last friday"},
	} {
		r := newRig(t)
		if _, err := r.handler(t).Answer(ctx(t), c.s, c.id, c.text); !errors.Is(err, slotanswer.ErrIncomplete) || len(r.calls) != 0 {
			t.Errorf("%s: error %v, calls %v; want ErrIncomplete and no call", name, err, r.calls)
		}
	}
	if _, err := newRig(t).handler(t).Answer(context.Background(), session, "clr_01ABC", "last friday"); !errors.Is(err, slotanswer.ErrIncomplete) {
		t.Errorf("a context with no deadline: %v; want ErrIncomplete", err)
	}
}

// A806: the handler is idempotent after the save. A transient Trust failure leaves v(N+1) stored; the retry of the same clarification skips the save and the interpreter and runs Trust again.
func TestARetryAfterAReevaluateFailureSkipsTheSaveAndRunsTrustAgain(t *testing.T) {
	r := newRig(t)
	r.intErr = errors.New("synthetic transient")
	if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); err == nil {
		t.Fatal("the first answer: no error from a failed re-evaluation")
	}
	saved := r.saved
	// The store now holds v2, created from clr_01ABC.
	r.prior = slotanswer.Prior{Intent: saved, IntentNode: r.prior.IntentNode, SubjectRef: r.prior.SubjectRef, Epoch: r.prior.Epoch, AnsweredBy: "clr_01ABC"}
	r.intErr = nil
	r.calls = nil
	res, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday")
	if err != nil {
		t.Fatalf("the retry: %v; want Trust to run again over the stored version", err)
	}
	want := []string{"question:ten_demo:clr_01ABC", "latest:ten_demo:int_01J9X3", "reevaluate:int_01J9X3@2"}
	if strings.Join(r.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("retry calls %v, want %v (no interpreter, no second save)", r.calls, want)
	}
	if res.IntentRef != "int_01J9X3@2" || res.Outcome != "ESCALATE" {
		t.Errorf("retry result %+v; want int_01J9X3@2 and Trust's outcome", res)
	}
}

func TestARetryNamingAnotherClarificationOrAnotherPrincipalIsStillRefused(t *testing.T) { // A806, A591, INV-12
	for name, c := range map[string]struct {
		mut  func(*rig)
		want error
	}{
		"v2 created from another clarification": {func(r *rig) {
			r.prior.AnsweredBy = "clr_01OTHER"
			r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64)
		}, slotanswer.ErrSuperseded},
		"v2 created by no answer": {func(r *rig) { r.prior.AnsweredBy = ""; r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64) }, slotanswer.ErrSuperseded},
		"another principal's v2": {func(r *rig) {
			r.prior.Intent = otherPrincipal(t)
			r.prior.AnsweredBy = "clr_01ABC"
			r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64)
		}, slotanswer.ErrNotFound},
	} {
		r := newRig(t)
		c.mut(r)
		if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v; want %v", name, err, c.want)
		}
		if r.called("interpret") || r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: calls %v; the interpreter, the store and Trust must not be reached", name, r.calls)
		}
	}
}

// A806, Codex on 591dd691: once the answer is durably saved, the recovery path stays open after the question expires; a new answer, or another clarification's, does not.
func TestARetryAfterTheQuestionExpiredStillRunsTrustAgain(t *testing.T) {
	r := newRig(t)
	r.ask.ExpiresAt = now
	r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64) // the stored version moved on
	r.prior.AnsweredBy = "clr_01ABC"                       // ... because this very clarification created it
	res, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday")
	if err != nil {
		t.Fatalf("the retry of a saved answer after the expiry: %v; want Trust to run again", err)
	}
	if !r.called("reevaluate") || r.called("interpret") || r.called("save") {
		t.Errorf("calls %v; want Trust only, no interpreter and no second save", r.calls)
	}
	if res.Outcome == "" {
		t.Errorf("result %+v; want Trust's outcome", res)
	}
}

func TestAnExpiredQuestionIsStillRefusedUnlessItsOwnSavedAnswerIsBeingRecovered(t *testing.T) { // A806, A591, INV-12
	for name, c := range map[string]struct {
		mut  func(*rig)
		want error
	}{
		"expired, version created from another clarification": {func(r *rig) {
			r.ask.ExpiresAt = now
			r.prior.AnsweredBy = "clr_01OTHER"
			r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64)
		}, slotanswer.ErrExpired},
		"expired, no answer saved yet": {func(r *rig) { r.ask.ExpiresAt = now }, slotanswer.ErrExpired},
		"expired, another principal's saved version": {func(r *rig) {
			r.ask.ExpiresAt = now
			r.prior.Intent = otherPrincipal(t)
			r.prior.AnsweredBy = "clr_01ABC"
			r.ask.IntentHash = "sha256:" + strings.Repeat("0", 64)
		}, slotanswer.ErrNotFound},
	} {
		r := newRig(t)
		c.mut(r)
		if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v; want %v", name, err, c.want)
		}
		if r.called("interpret") || r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: calls %v; nothing may be reached", name, r.calls)
		}
	}
}

// A590, INV-12, SR on e7a4501e: another principal's question is "no such question" whatever its mode or expiry; the mode of a question is told only to its owner.
func TestAnotherPrincipalsQuestionIsNotFoundWhateverItsModeOrExpiry(t *testing.T) {
	for name, mut := range map[string]func(*rig){
		"an OPTIONS question":         func(r *rig) { r.ask.Mode = "OPTIONS" },
		"an ATTRIBUTE question":       func(r *rig) { r.ask.Mode = "ATTRIBUTE" },
		"an expired question":         func(r *rig) { r.ask.ExpiresAt = now },
		"an expired OPTIONS question": func(r *rig) { r.ask.Mode = "OPTIONS"; r.ask.ExpiresAt = now },
	} {
		r := newRig(t)
		r.prior.Intent = otherPrincipal(t)
		r.ask.IntentHash = r.prior.Intent.Hash()
		mut(r)
		if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); !errors.Is(err, slotanswer.ErrNotFound) {
			t.Errorf("%s: error %v; want %v", name, err, slotanswer.ErrNotFound)
		}
		if r.called("interpret") || r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: calls %v; nothing may be reached", name, r.calls)
		}
	}
}

// A795 item 3, A814 item 3: the version an answer made is saved with the clarification it answers.
func TestTheAnswerIsSavedWithTheClarificationItAnswers(t *testing.T) {
	r := newRig(t)
	if _, err := r.handler(t).Answer(ctx(t), session, "clr_01ABC", "last friday"); err != nil {
		t.Fatal(err)
	}
	if r.savedFor != "clr_01ABC" {
		t.Errorf("saved for %q; want clr_01ABC", r.savedFor)
	}
}

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (r *rig) After(time.Duration) <-chan time.Time { panic("synthetic clock: After is not used here") }
