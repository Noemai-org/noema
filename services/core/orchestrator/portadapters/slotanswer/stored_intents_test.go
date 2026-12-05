package slotanswer_test

// A814 item 3, A827 (interim, relayed; REQ-AMB-004; INV-12, INV-16): the intents adapter reads the latest stored version of an intent for the session's tenant, restores it verbatim, and
// fills AnsweredBy from the Record; it saves the next version with the clarification it answers. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

var errRestoreSynthetic = errors.New("synthetic restore failure")

type siRows struct {
	row    intentstore.Admitted
	err    error
	tenant string
	id     string
}

func (r *siRows) LatestOf(_ context.Context, tenantID, intentID string) (intentstore.Admitted, error) {
	r.tenant, r.id = tenantID, intentID
	return r.row, r.err
}

type siChain struct {
	rows  []chain.Row
	err   error
	calls int
}

func (c *siChain) Chain(context.Context, string) ([]chain.Row, error) {
	c.calls++
	return c.rows, c.err
}

type siRestorer struct {
	intent understanding.AdmittedIntent
	err    error
	doc    []byte
	hash   string
}

func (r *siRestorer) Restore(stored []byte, wantHash string) (understanding.AdmittedIntent, error) {
	r.doc, r.hash = stored, wantHash
	return r.intent, r.err
}

type siSaver struct {
	actor string
	a     intentstore.Admitted
	ans   intentstore.Answered
	err   error
	calls int
}

func (s *siSaver) SaveAnswering(_ context.Context, actor string, a intentstore.Admitted, ans intentstore.Answered) (intentstore.Ref, error) {
	s.calls++
	s.actor, s.a, s.ans = actor, a, ans
	return intentstore.Ref{}, s.err
}

func chainRows(clr string) []chain.Row {
	row := func(seq int64, kind, obj string, p map[string]any) chain.Row {
		b, _ := json.Marshal(p)
		s := string(b)
		return chain.Row{Seq: seq, EventType: kind, ObjectRef: obj, CorrelationID: corr, Actor: "user:usr_88213", Payload: &s}
	}
	return []chain.Row{
		row(1, "INTENT_ADMITTED", "int_01J9X3", map[string]any{"intent_id": "int_01J9X3", "version": 1}),
		row(2, "CLARIFICATION_ANSWERED", clr, map[string]any{"clarification_id": clr}),
		row(3, "INTENT_ADMITTED", "int_01J9X3", map[string]any{"intent_id": "int_01J9X3", "version": 2}),
	}
}

func newStored(t *testing.T) (slotanswer.StoredIntents, *siRows, *siChain, *siRestorer, *siSaver) {
	t.Helper()
	a := prior(t).Intent
	rows := &siRows{row: intentstore.Admitted{TenantID: "ten_demo", IntentID: "int_01J9X3", Version: 2, IntentNode: "fin.payments.exception.investigate", IntentHash: a.Hash(),
		CorrelationID: corr, JSON: a.JSON(), LogicalResolutionEpoch: 3, SubjectRef: "fin.transaction:TX88213"}}
	ch := &siChain{rows: chainRows("clr_01ABC")}
	rs := &siRestorer{intent: a}
	sv := &siSaver{}
	return slotanswer.StoredIntents{Rows: rows, Chain: ch, Restorer: rs, Saver: sv, Actor: func(s understanding.Session) (string, error) { return "user:" + s.PrincipalID, nil }}, rows, ch, rs, sv
}

func TestTheLatestVersionIsRestoredVerbatimForTheSessionsTenantWithTheClarificationThatMadeIt(t *testing.T) {
	si, rows, _, rs, _ := newStored(t)
	p, ok, err := si.Latest(ctx(t), session, "int_01J9X3")
	if err != nil || !ok {
		t.Fatalf("Latest: %v %v", ok, err)
	}
	if rows.tenant != session.TenantID || rows.id != "int_01J9X3" {
		t.Errorf("read for tenant %q intent %q; want the session's tenant and the asked intent", rows.tenant, rows.id)
	}
	if string(rs.doc) != string(rows.row.JSON) || rs.hash != rows.row.IntentHash {
		t.Errorf("Restore got the stored document and hash %v; want exactly the stored ones and nothing from the session", rs.hash)
	}
	if p.Intent.Hash() != rows.row.IntentHash || p.IntentNode != rows.row.IntentNode || p.SubjectRef != rows.row.SubjectRef || p.Epoch != 3 || p.AnsweredBy != "clr_01ABC" {
		t.Errorf("prior %+v; want the restored intent, its node, subject, epoch and AnsweredBy clr_01ABC", p)
	}
}

func TestAnIntentThatIsNotThereIsNotFoundAndAFailureIsAnError(t *testing.T) {
	si, rows, _, rs, _ := newStored(t)
	rows.err = intentstore.ErrNotFound
	if p, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); ok || err != nil || p.AnsweredBy != "" {
		t.Errorf("not found: %v %v; want (zero, false, nil) so the handler answers no such question", ok, err)
	}
	rows.err = errors.New("synthetic")
	if _, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); ok || err == nil {
		t.Errorf("a read failure: %v %v; want an error", ok, err)
	}
	rows.err = nil
	rs.err = errRestoreSynthetic
	if _, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); ok || !errors.Is(err, errRestoreSynthetic) {
		t.Errorf("a restore failure: %v %v; want the error, never not found (fail closed)", ok, err)
	}
}

func TestTheChainIsReadOnlyForAVersionAboveOneAndAFailureToReadItIsAnError(t *testing.T) {
	si, rows, ch, _, _ := newStored(t)
	rows.row.Version = 1
	if p, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); err != nil || !ok || p.AnsweredBy != "" || ch.calls != 0 {
		t.Errorf("version 1: %v %v answeredBy %q, %d chain reads; want none read and no answer", ok, err, p.AnsweredBy, ch.calls)
	}
	rows.row.Version = 2
	ch.err = errors.New("synthetic")
	if _, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); ok || err == nil {
		t.Errorf("an unreadable chain: %v %v; want an error (an unproved answer must not read as none)", ok, err)
	}
	ch.err = nil
	ch.rows = nil // a version above one with no proof reads as not answered by this clarification: the handler then answers superseded
	if p, ok, err := si.Latest(ctx(t), session, "int_01J9X3"); err != nil || !ok || p.AnsweredBy != "" {
		t.Errorf("no proof: %v %v answeredBy %q; want ok and no answer", ok, err, p.AnsweredBy)
	}
}

func TestTheNextVersionIsSavedWithTheClarificationItAnswers(t *testing.T) {
	si, rows, _, _, sv := newStored(t)
	p, _, _ := si.Latest(ctx(t), session, "int_01J9X3")
	next := p.Intent
	if err := si.SaveNext(ctx(t), session, p, next, "clr_01ABC"); err != nil {
		t.Fatalf("SaveNext: %v", err)
	}
	if sv.calls != 1 || sv.actor != "user:usr_88213" || sv.ans.ClarificationID != "clr_01ABC" {
		t.Fatalf("saver %+v; want one save by the session's principal for clr_01ABC", sv)
	}
	if sv.a.TenantID != "ten_demo" || sv.a.IntentID != "int_01J9X3" || sv.a.IntentHash != next.Hash() || string(sv.a.JSON) != string(next.JSON()) || sv.a.CorrelationID != corr ||
		sv.a.SubjectRef != rows.row.SubjectRef || sv.a.LogicalResolutionEpoch != rows.row.LogicalResolutionEpoch || sv.a.IntentNode != rows.row.IntentNode {
		t.Errorf("saved %+v; want the next version's document and hash with the prior's node, subject and epoch", sv.a)
	}
}

func TestASaveThatIsNotWellFormedOrNotPossibleSavesNothing(t *testing.T) {
	si, _, _, _, sv := newStored(t)
	p, _, _ := si.Latest(ctx(t), session, "int_01J9X3")
	if err := si.SaveNext(ctx(t), session, p, p.Intent, "not-a-clarification"); err == nil || sv.calls != 0 {
		t.Errorf("a bad clarification id: %v, %d saves; want an error and none", err, sv.calls)
	}
	si.Actor = func(understanding.Session) (string, error) { return "", errors.New("no actor") }
	if err := si.SaveNext(ctx(t), session, p, p.Intent, "clr_01ABC"); err == nil || sv.calls != 0 {
		t.Errorf("no actor: %v, %d saves; want an error and none", err, sv.calls)
	}
	si.Actor = func(s understanding.Session) (string, error) { return "user:" + s.PrincipalID, nil }
	si.Subject = func(a understanding.AdmittedIntent) (string, bool) { return "fin.transaction:TX99999", true }
	if err := si.SaveNext(ctx(t), session, p, p.Intent, "clr_01ABC"); !errors.Is(err, slotanswer.ErrSubjectChanged) || sv.calls != 0 {
		t.Errorf("a changed subject: %v, %d saves; want ErrSubjectChanged and none", err, sv.calls)
	}
	si.Subject = nil
	sv.err = errors.New("synthetic")
	if err := si.SaveNext(ctx(t), session, p, p.Intent, "clr_01ABC"); err == nil {
		t.Error("a failed save was not reported")
	}
}
