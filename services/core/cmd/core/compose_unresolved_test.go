package main

// AMB-02 (REQ-AMB-002, REQ-AMB-004, REQ-AMB-006, REQ-TRU-001, US-02, US-11, PUS-01; INV-02, INV-03, INV-06, INV-12, INV-19, EC-E16): a person's message whose subject is open, from the message to the
// question on the Record and on to the answer through the mounted route. compose_unresolved_world_test.go says what is real and what is a double. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

const unrAsked = "INTENT_ADMITTED CANDIDATES_RESOLVED DECISION_MADE CLARIFICATION_REQUESTED INVESTIGATION_STATE_CHANGED"

// US-02, from the message to the question and to the answer: Trust asks, the question is on the Record before the investigation waits for its answer, and the person's choice takes the next version to
// a decision on evidence that names what they chose.
func TestAMB02AMessageWithAnOpenSubjectIsAskedAboutOnTheRecordAndItsAnswerIsTaken(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	n := len(w.events())
	res, err := w.say(unrSession)
	if err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" || w.state() != "AWAITING_CLARIFICATION" {
		t.Fatalf("%+v, %v; stored %s, events %s", res.Investigation, err, w.state(), w.since(n))
	}
	if ev := w.since(n); ev != "INVESTIGATION_STATE_CHANGED "+unrAsked {
		t.Fatalf("events %s; want the question recorded and then the wait", ev)
	}
	if len(w.model.texts) != 1 || len(w.ev.reads) != 0 || w.read.refused != 0 || w.source.calls.Load() == 0 {
		t.Errorf("model asked %v, %d evidence reads, %d refused, %d candidate reads; want one message and candidates alone", w.model.texts, len(w.ev.reads), w.read.refused, w.source.calls.Load())
	}
	q := w.lastQuestion()
	if q.Round != 1 || q.Options == nil || len(*q.Options) != 2 || q.NoneOptionId == nil {
		t.Fatalf("the question %+v", q)
	}
	w.ungranted()

	n = len(w.events())
	if rec := w.post(q.ClarificationId, (*q.Options)[0].OptionId); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d body %s; events %s", rec.Code, rec.Body.String(), w.since(n))
	}
	var ref string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT json -> 'slots' -> 'subject_resource' ->> 'resolved_ref' FROM admitted_intent WHERE intent_id = $1 AND version = 2`, unrIntent).Scan(&ref); err != nil || ref != w.refOf((*q.Options)[0].Label) {
		t.Errorf("version 2 names %q, %v; want what the label said", ref, err)
	}
	// Two equal candidates: the person's choice settles which (A1969), and that evaluation read its evidence, because version 2 names its subject. This world's ownership says it is not theirs, so it ends.
	if ev := w.since(n); ev != "CLARIFICATION_ANSWERED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED "+resWentOn || w.state() != "REJECTED" || len(w.ev.reads) != 1 || w.read.refused != 0 {
		t.Errorf("events %s, state %s, %d reads", ev, w.state(), len(w.ev.reads))
	}
}

// PUS-01, US-11, REQ-AMB-006: "none of these" leaves the subject open. Trust asks again on no evidence, and after the second round it hands off. No read is made for a subject nobody named.
func TestAMB02AnAnswerThatLeavesTheSubjectOpenIsAskedAgainAndHandedOffAfterTheRoundLimit(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	if _, err := w.say(unrSession); err != nil {
		t.Fatal(err)
	}
	const answer = "CLARIFICATION_ANSWERED INTENT_ADMITTED INVESTIGATION_STATE_CHANGED INVESTIGATION_STATE_CHANGED CANDIDATES_RESOLVED DECISION_MADE "
	for round, c := range []struct{ events, state string }{{answer + "CLARIFICATION_REQUESTED INVESTIGATION_STATE_CHANGED", "AWAITING_CLARIFICATION"}, {answer + "INVESTIGATION_STATE_CHANGED", "ESCALATING"}} {
		q, n := w.lastQuestion(), len(w.events())
		if int(q.Round) != round+1 {
			t.Fatalf("the question is of round %d; want %d", q.Round, round+1)
		}
		if rec := w.post(q.ClarificationId, *q.NoneOptionId); rec.Code != http.StatusAccepted {
			t.Fatalf("round %d: status %d body %s, state %s; events %s", round+1, rec.Code, rec.Body.String(), w.state(), w.since(n))
		}
		if ev := w.since(n); ev != c.events || w.state() != c.state || w.versions() != round+2 {
			t.Errorf("round %d: events %s, state %s, %d versions; want %s and %s", round+1, ev, w.state(), w.versions(), c.events, c.state)
		}
	}
	if len(w.ev.reads) != 0 || w.read.refused != 2 {
		t.Errorf("%d reads, %d refusals; want no evidence for an open subject", len(w.ev.reads), w.read.refused)
	}
	w.ungranted()
}

// US-02, US-11: ten minutes later the options have lapsed and the subject is still open. The late answer selects nothing and a new question is asked, on no evidence.
func TestAMB02LapsedOptionsOfAnOpenSubjectAreAskedAboutAgain(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	if _, err := w.say(unrSession); err != nil {
		t.Fatal(err)
	}
	q := w.lastQuestion()
	w.clk.Advance(10 * time.Minute)
	rec := w.post(q.ClarificationId, "opt_1")
	next := w.lastQuestion()
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"STALE_CANDIDATE_SET"`) || next.ClarificationId == q.ClarificationId || w.state() != "AWAITING_CLARIFICATION" || w.versions() != 1 || len(w.ev.reads) != 0 {
		t.Errorf("status %d body %s, state %s, %d versions, %d reads", rec.Code, rec.Body.String(), w.state(), w.versions(), len(w.ev.reads))
	}
}

// A1971: what Trust answers for each other way an intent can be open. What the pack has a question for is asked; everything else is a recorded handoff, and nobody is said to have been asked.
func TestAMB02WhatTrustAnswersForEveryOpenIntent(t *testing.T) {
	t.Parallel()
	const handoff = "INTENT_ADMITTED CANDIDATES_RESOLVED DECISION_MADE INVESTIGATION_STATE_CHANGED INVESTIGATION_STATE_CHANGED"
	const handedOff = "INTENT_ADMITTED DECISION_MADE INVESTIGATION_STATE_CHANGED INVESTIGATION_STATE_CHANGED"
	const askedSlot = "INTENT_ADMITTED DECISION_MADE CLARIFICATION_REQUESTED INVESTIGATION_STATE_CHANGED"
	resolve := func(kind string, doc map[string]any) {
		docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "surface_form": "the transfer", "resolved_ref": kind + ":TX0001", "confidence": 9000}
	}
	_, kind := tiOwnedNode(t)
	for name, c := range map[string]struct {
		change        func(map[string]any)
		rows          func(*unrWorld)
		events, state string
	}{
		"the subject is missing": {change: func(d map[string]any) { delete(docSlots(d), "subject_resource") }, events: unrAsked, state: "AWAITING_CLARIFICATION"},
		"no candidates":          {rows: func(w *unrWorld) { w.source.rows[clzUser] = nil }, events: handoff, state: "ESCALATING"},
		"one candidate":          {rows: func(w *unrWorld) { w.source.rows[clzUser] = w.source.rows[clzUser][:1] }, events: handoff, state: "ESCALATING"},
		"too many candidates": {rows: func(w *unrWorld) {
			for i := range 5 {
				w.source.rows[clzUser] = append(w.source.rows[clzUser], ccRow(fmt.Sprintf("TX001%d", i), fmt.Sprintf("2026-11-18T0%d:20:00Z", i+6)))
			}
		}, events: handoff, state: "ESCALATING"},
		"another required slot is missing": {change: func(d map[string]any) { resolve(kind, d); delete(docSlots(d), "question_type") }, events: handedOff, state: "ESCALATING"},
		"a flag with every slot resolved": {change: func(d map[string]any) {
			resolve(kind, d)
			d["ambiguity_flags"] = []any{"COUNTERPARTY_MULTIPLE_MATCH"}
		}, events: handedOff, state: "ESCALATING"},
		"no time to search in": {change: func(d map[string]any) { delete(docSlots(d), "when") }, events: askedSlot, state: "AWAITING_CLARIFICATION"},
	} {
		w := newUnrWorld(t, c.change)
		if c.rows != nil {
			c.rows(w)
		}
		n := len(w.events())
		if res, err := w.say(unrSession); err != nil || string(res.Investigation.State) != c.state || w.state() != c.state {
			t.Errorf("%s: %+v, %v; want %s", name, res.Investigation, err, c.state)
		}
		if ev := w.since(n); ev != "INVESTIGATION_STATE_CHANGED "+c.events || len(w.ev.reads) != 0 || w.read.refused != 0 {
			t.Errorf("%s: events %s, %d reads, %d refused; want %s", name, ev, len(w.ev.reads), w.read.refused, c.events)
		}
		w.ungranted()
	}
}

// INV-12: another person's session, or another tenant's, runs nothing of this message; and asked directly about the open intent, Trust reads no candidate for either.
func TestAMB02AnotherPersonsOpenIntentIsNeverAskedAbout(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	n := len(w.events())
	bob, other := unrSession, unrSession
	bob.PrincipalID, other.TenantID = "usr_bob", "ten_bb"
	for name, s := range map[string]orchestrator.Session{"another person": bob, "another tenant": other} {
		if res, err := w.say(s); !errors.Is(err, orchestrator.ErrNoInputReceived) || len(res.Changes) != 0 {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
	}
	if len(w.events()) != n || len(w.model.texts) != 0 {
		t.Fatalf("events %s, model asked %v; want nothing", w.since(n), w.model.texts)
	}
	if _, err := w.say(unrSession); err != nil {
		t.Fatal(err)
	}
	reads := w.source.calls.Load()
	for name, s := range map[string]orchestrator.Session{"another person": bob, "another tenant": other} {
		d, err := w.c.Ports.Trust.Decide(orchestrator.WithTurnID(clzCtx(t), w.nextTurn()), s, unrIntent+"@1", orchestrator.EvidenceRef{})
		if err == nil && d.Outcome != contracts.EnumsV1DecisionOutcomeREJECT {
			t.Errorf("%s: %+v; want a refusal", name, d)
		}
	}
	if w.source.calls.Load() != reads || strings.Count(strings.Join(w.events(), " "), "CLARIFICATION_REQUESTED") != 1 {
		t.Errorf("%d candidate reads after %d, events %s", w.source.calls.Load(), reads, strings.Join(w.events(), " "))
	}
}

// REQ-INP-003, INV-21: the same message run again moves nothing and asks nothing, and Trust asked again under the same turn gives the question it already recorded.
func TestAMB02TheSameMessageRunAgainAsksOnce(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	if _, err := w.say(unrSession); err != nil {
		t.Fatal(err)
	}
	n := len(w.events())
	if _, err := w.say(unrSession); !errors.Is(err, orchestrator.ErrRecordFailed) {
		t.Errorf("the message run again: %v; want the first move refused", err)
	}
	d, err := w.c.Ports.Trust.Decide(orchestrator.WithTurnID(clzCtx(t), resRequest), unrSession, unrIntent+"@1", orchestrator.EvidenceRef{})
	if err != nil || d.Outcome != contracts.EnumsV1DecisionOutcomeCLARIFY || w.stored(d.ID).ClarificationId != w.lastQuestion().ClarificationId {
		t.Errorf("Trust again: %+v, %v; want the recorded question", d, err)
	}
	if len(w.events()) != n || len(w.model.texts) != 1 {
		t.Errorf("events %s, model asked %d times; want nothing new", w.since(n), len(w.model.texts))
	}
}

// EC-E16: the process stops between the decision and the move (here the database refuses the move). The question is on the Record and the investigation does not say it waits. The person's answer to that
// question finishes it, once the run can no longer be alive.
func TestAMB02AStopBetweenTheQuestionAndTheMoveIsFinishedByTheAnswer(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	exec := func(sql string) {
		t.Helper()
		if _, err := w.admin.Exec(clzCtx(t), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE FUNCTION synthetic_stop() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic stop'; END $$`)
	exec(`CREATE TRIGGER synthetic_stop BEFORE UPDATE ON investigation FOR EACH ROW WHEN (NEW.state = 'AWAITING_CLARIFICATION') EXECUTE FUNCTION synthetic_stop()`)
	n := len(w.events())
	if res, err := w.say(unrSession); !errors.Is(err, orchestrator.ErrRecordFailed) || res.Investigation.State != "INTERPRETING" || w.state() != "INTERPRETING" {
		t.Fatalf("%+v, %v; stored %s", res.Investigation, err, w.state())
	}
	if ev := w.since(n); ev != "INVESTIGATION_STATE_CHANGED "+strings.TrimSuffix(unrAsked, " INVESTIGATION_STATE_CHANGED") {
		t.Fatalf("events %s", ev)
	}
	exec(`DROP TRIGGER synthetic_stop ON investigation`)
	q := w.lastQuestion()
	if rec := w.post(q.ClarificationId, *q.NoneOptionId); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("while the run could be alive: status %d body %s", rec.Code, rec.Body.String())
	}
	w.clk.Advance(30 * time.Second) // the run timeout of this composition
	if rec := w.post(q.ClarificationId, *q.NoneOptionId); rec.Code != http.StatusAccepted || w.state() != "AWAITING_CLARIFICATION" || w.lastQuestion().Round != 2 {
		t.Errorf("status %d body %s, state %s, round %d; want the second question", rec.Code, rec.Body.String(), w.state(), w.lastQuestion().Round)
	}
	w.ungranted()
}

type unrAnswer struct {
	ref orchestrator.EvidenceRef
	err error
}

func (a unrAnswer) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	return a.ref, a.err
}

// INV-06, INV-19: only the adapter's own refusal of an intent with no target is said to be one. It stays in the error, any other failure and any answer pass unchanged, and a missing port stays missing.
func TestAMB02OnlyTheAdaptersRefusalSaysThereIsNoTarget(t *testing.T) {
	t.Parallel()
	down := errors.New("synthetic: a source is down")
	refused := fmt.Errorf("synthetic: %w", readseal.ErrNoTransaction)
	if _, err := namesNoTarget(unrAnswer{err: refused}).Read(clzCtx(t), unrSession, "int_x@1"); !errors.Is(err, orchestrator.ErrNoTarget) || !errors.Is(err, readseal.ErrNoTransaction) || runSentinelName(err) != "ErrNoTarget" {
		t.Errorf("a refusal: %v, named %s", err, runSentinelName(err))
	}
	if _, err := namesNoTarget(unrAnswer{err: down}).Read(clzCtx(t), unrSession, "int_x@1"); !errors.Is(err, down) || errors.Is(err, orchestrator.ErrNoTarget) {
		t.Errorf("another failure: %v", err)
	}
	sealed := orchestrator.EvidenceRef{SnapshotID: "evs_synth01"}
	if ref, err := namesNoTarget(unrAnswer{ref: sealed}).Read(clzCtx(t), unrSession, "int_x@1"); err != nil || ref != sealed {
		t.Errorf("an answer: %+v, %v", ref, err)
	}
	if namesNoTarget(nil) != nil {
		t.Error("a missing port must stay missing, so that no runner is built over it")
	}
}

// A1971: when the pack has no words for a question about candidates the message is handed off (the test takes any such words out); and a pack that has a question for the missing part has it asked.
func TestAMB02TheTenantsWordsDecideBetweenAQuestionAndAHandoff(t *testing.T) {
	t.Parallel()
	w := newUnrWorld(t, nil)
	words, err := questionWordsOf(clzTenant, evqSet(t, packWithoutTexts(t, membersOf(w.pack), questionKeysOf(t, string(w.pack.Pack))...), "en-NG"), templatesFromSets)
	if err != nil {
		t.Fatal(err)
	}
	w.svc.Questions = packQuestions{clzTenant: words}
	if res, err := w.say(unrSession); err != nil || res.Investigation.State != "ESCALATING" || strings.Contains(strings.Join(w.events(), " "), "CLARIFICATION_REQUESTED") {
		t.Errorf("no words: %+v, %v; events %v", res.Investigation, err, w.events())
	}

	_, kind := tiOwnedNode(t)
	w = newUnrWorld(t, func(d map[string]any) {
		docSlots(d)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "surface_form": "the transfer", "resolved_ref": kind + ":TX0001", "confidence": 9000}
		delete(docSlots(d), "question_type")
	})
	w.asks(func(pack string) string { return withSlotKey(t, pack, "question_type", "pack.ask.topic") }, "pack.ask.topic")
	if res, err := w.say(unrSession); err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" {
		t.Fatalf("a question for the part: %+v, %v", res.Investigation, err)
	}
	if q := w.lastQuestion(); q.Slot != "question_type" || q.QuestionKey != "pack.ask.topic" || *q.Mode != contracts.ClarificationV1ModeSLOT || q.CandidateSetId != nil {
		t.Errorf("the question %+v", q)
	}
	w.ungranted()
}

// A1970 (REQ-AMB-007, REQ-VOI-003, INV-02): the same message, with every part resolved. Heard at or above the pack's threshold, it runs exactly as when it is typed; below it, the person is asked and
// nothing is read or granted.
func TestAMB04AClearSpokenMessageRunsAsATypedOneAndAnUnclearOneIsAskedAbout(t *testing.T) {
	t.Parallel()
	_, kind := tiOwnedNode(t)
	say := func(heard int) (*unrWorld, string) {
		w := newUnrWorldHeard(t, func(d map[string]any) {
			docSlots(d)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "surface_form": "the transfer", "resolved_ref": kind + ":TX0001", "confidence": 9000}
			d["ambiguity_flags"] = []any{}
			for _, slot := range docSlots(d) {
				slot.(map[string]any)["confidence"] = 9900
			}
			if heard != 0 {
				src := d["source"].(map[string]any)
				src["channel"], src["asr_confidence"] = "voice", heard
			}
		}, heard != 0)
		n := len(w.events())
		if _, err := w.say(unrSession); err != nil {
			t.Fatalf("heard at %d: %v; events %s", heard, err, w.since(n))
		}
		w.ungranted()
		return w, w.since(n)
	}
	typed, typedEvents := say(0)
	clear, clearEvents := say(8500)
	if !strings.Contains(typedEvents, "EVIDENCE_READ") || clearEvents != typedEvents || clear.state() != typed.state() {
		t.Errorf("clear speech: %s, %s; typed: %s, %s", clearEvents, clear.state(), typedEvents, typed.state())
	}
	unclear, events := say(8499)
	if q := unclear.lastQuestion(); events != "INVESTIGATION_STATE_CHANGED INTENT_ADMITTED DECISION_MADE CLARIFICATION_REQUESTED INVESTIGATION_STATE_CHANGED" || unclear.state() != "AWAITING_CLARIFICATION" || string(q.Slot) != firstAskable(t, unclear.pack.Pack, unclear.node()) || len(unclear.ev.reads) != 0 || unclear.source.calls.Load() != 0 {
		t.Errorf("unclear speech: %s, %s, question %+v, %d reads", events, unclear.state(), q, len(unclear.ev.reads))
	}
}

// Two processes run one received message at the same moment: one question is on the Record, once, and the investigation waits for its answer. The run that lost says so with an error.
func TestAMB02TwoRunsOfOneMessageAskOnce(t *testing.T) {
	t.Parallel()
	for range 3 {
		w := newUnrWorld(t, nil)
		errs := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := w.say(unrSession)
				errs <- err
			}()
		}
		failed := 0
		for range 2 {
			if <-errs != nil {
				failed++
			}
		}
		asked := strings.Count(strings.Join(w.events(), " "), "CLARIFICATION_REQUESTED")
		if failed != 1 || asked != 1 || w.state() != "AWAITING_CLARIFICATION" {
			t.Errorf("%d runs failed, %d questions, state %s; events %v", failed, asked, w.state(), w.events())
		}
		w.ungranted()
	}
}
