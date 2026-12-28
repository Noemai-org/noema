package main

// US-13 (REQ-RES-005, REQ-API-008, REQ-RES-004; EC-S16, EC-X17; INV-03, INV-04, INV-19, INV-20, AGENT-12): the source says a change is under way; the answer waits; the change lands; the investigation ends on what
// the source then says. The world is us13_world_test.go's. All data is SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var us13Session = orchestrator.Session{TenantID: clzTenant, PrincipalID: clzUser, Role: "end_user", AuthnRef: "ses_" + strings.Repeat("a", 32), PrincipalType: "end_user", AssertedBy: "synthetic_idp"}

func (w *us13World) ask() {
	w.t.Helper()
	if _, err := w.resWorld.runner.RunWrite(clzCtx(w.t), us13Session, orchestrator.Turn{InvestigationID: resInv, CorrelationID: ansCorr, Text: "Where is it?", InputReceivedRef: resInput, RequestID: resRequest}); err != nil {
		w.t.Fatalf("the first evaluation: %v; events %v", err, w.events())
	}
}

// tell has the relay give the notice, which says the change has landed whatever the source says.
func (w *us13World) tell(id string) {
	w.relay.send(`{"schema_version":"1.0","source":"` + w.words.NoticeSource + `","event_id":"` + id + `","event_type":"` + w.words.NoticeType + `","occurred_at":"2026-12-09T09:00:10Z","payload":{"` + w.words.NoticeMember + `":"` + w.words.Transaction + `"}}`)
}

// text is one text the admin's query gives.
func (w *us13World) text(q string) (s string) {
	w.t.Helper()
	if err := w.admin.QueryRow(clzCtx(w.t), q).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// decided is what Trust recorded, in order: the classification of each reconciliation, and each decision.
func (w *us13World) decided() string {
	w.t.Helper()
	return w.text(`SELECT coalesce(string_agg(coalesce(payload ->> 'classification', payload ->> 'decision_outcome'), ', ' ORDER BY seq), '') FROM record_event WHERE event_type IN ('STATE_RECONCILED', 'DECISION_MADE')`)
}

// shown is every text a person was shown.
func (w *us13World) shown() string {
	w.t.Helper()
	return w.text(`SELECT coalesce(string_agg(payload::text, ' ' ORDER BY seq), '') FROM record_event WHERE event_type IN ('EXPLANATION_RENDERED', 'EXPLANATION_BLOCKED')`)
}

// wroteNothing is INV-03 over the whole run: no grant, no dispatch and a Record that verifies. The runner's Executor and Verifier fail the test when called.
func (w *us13World) wroteNothing() {
	w.t.Helper()
	if n := w.text(`SELECT count(*)::text FROM decision_grant`); n != "0" {
		w.t.Errorf("%s grants", n)
	}
	for _, e := range []string{"GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if n := w.count(e); n != 0 {
			w.t.Errorf("%s %d times", e, n)
		}
	}
	if _, err := chain.Verify(clzCtx(w.t), w.admin, clzTenant); err != nil {
		w.t.Errorf("the Record does not verify: %v", err)
	}
}

// waiting asks, and wants the answer to wait, with nothing said, until the change began plus the pack's seconds.
func (w *us13World) waiting() time.Time {
	w.t.Helper()
	w.ask()
	until := w.clk.Now().Add(-10*time.Minute + time.Duration(w.words.WaitSeconds)*time.Second)
	if a := w.about(); w.state() != "WAITING" || !a.WaitUntil.Equal(until) || w.shown() != "" || w.decided() != "" {
		w.t.Fatalf("%s until %v, decided %q, shown %q; want WAITING until %v and nothing said", w.state(), a.WaitUntil, w.decided(), w.shown(), until)
	}
	return until
}

func TestUS13TheAnswerWaitsAndEndsOnWhatTheSourceThenSays(t *testing.T) {
	t.Parallel()
	w := newUS13World(t, true)
	w.waiting()
	w.advance(10 * time.Second)
	w.source.undone(t, w.clk.Now())
	w.tell("evt-1")
	w.tell("evt-1") // delivered twice
	w.pass()
	w.pass()
	if w.state() != "COMPLETED" || w.decided() != "COMPENSATION_CONFIRMED, ALLOW" || !strings.Contains(w.shown(), w.words.Cites) {
		t.Errorf("%s, decided %s, shown %s", w.state(), w.decided(), w.shown())
	}
	if n := w.count("INBOUND_EVENT_RECEIVED"); n != 1 || w.triggers() != "NOTICE 4" || w.count("CONTEXT_SNAPSHOT_SEALED") != 2 || w.inbox() != "evt-1 TRIGGERED" {
		t.Errorf("%d notices on the Record, triggers %s, %d readings, inbox %s", n, w.triggers(), w.count("CONTEXT_SNAPSHOT_SEALED"), w.inbox())
	}
	w.wroteNothing()
}

// INV-19, INV-20: a notice that lies is read against the source and changes nothing a person is told: the wait goes on, to the same time.
func TestUS13ANoticeAheadOfItsSourceProvesNothing(t *testing.T) {
	t.Parallel()
	w := newUS13World(t, true)
	until := w.waiting()
	w.advance(10 * time.Second)
	w.tell("evt-1")
	w.pass()
	if a := w.about(); w.state() != "WAITING" || !a.WaitUntil.Equal(until) || w.shown() != "" || w.decided() != "" || w.count("CONTEXT_SNAPSHOT_SEALED") != 2 {
		t.Errorf("%s until %v, decided %q, shown %q", w.state(), a.WaitUntil, w.decided(), w.shown())
	}
	w.source.undone(t, w.clk.Now()) // and the notice that comes when it is so ends it
	w.tell("evt-2")
	w.pass()
	if w.state() != "COMPLETED" || w.decided() != "COMPENSATION_CONFIRMED, ALLOW" {
		t.Errorf("%s, decided %s", w.state(), w.decided())
	}
	w.wroteNothing()
}

// A2313 (OD-P-327; REQ-RES-004, INV-19): what came back is not the whole amount, in one entry. It is never told as confirmed, and it is not told as a completed transfer either: a person gets it, and nothing is written.
func TestUS13AReturnThatIsNotTheWholeAmountGoesToAPerson(t *testing.T) {
	t.Parallel()
	for name, parts := range map[string]func(whole int64) []int64{
		"smaller":    func(whole int64) []int64 { return []int64{whole - 1} },
		"larger":     func(whole int64) []int64 { return []int64{whole + 1} },
		"two halves": func(whole int64) []int64 { return []int64{whole / 2, whole / 2} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newUS13World(t, true)
			w.waiting()
			w.advance(10 * time.Second)
			w.source.undoneInParts(t, w.clk.Now(), parts(w.source.amount(t))...)
			w.tell("evt-1")
			w.pass()
			w.escalated()
			if strings.Contains(w.shown(), w.words.Cites) {
				t.Errorf("a person was told it is confirmed: %s", w.shown())
			}
		})
	}
}

// REQ-RES-005 "a deadline": nothing lands and no notice comes. At the time and not before it, Trust answers as it does today when the pack names no time.
func TestUS13WithNothingLandedTheTimeEndsTheWaitInAnEscalation(t *testing.T) {
	t.Parallel()
	w := newUS13World(t, true)
	until := w.waiting()
	w.advance(until.Sub(w.clk.Now()) - time.Second)
	if applied, err := w.cont.expire(clzCtx(t), clzTenant, resInv); err != nil || applied {
		t.Fatalf("before its time: %v, %v", applied, err)
	}
	w.advance(time.Second)
	w.cont = w.process() // the process restarted meanwhile
	w.cont.runner = w.resWorld.runner
	if applied, err := w.cont.expire(clzCtx(t), clzTenant, resInv); err != nil || !applied {
		t.Fatalf("at its time: %v, %v", applied, err)
	}
	w.cont.wg.Wait()
	w.escalated()
	if w.triggers() != "DEADLINE 4" {
		t.Errorf("triggers %s", w.triggers())
	}
}

// With the shipped rules, which name no time, the first answer is the one of today.
func TestUS13WithNoTimeInThePackTheFirstAnswerEscalates(t *testing.T) {
	t.Parallel()
	w := newUS13World(t, false)
	w.ask()
	w.escalated()
}

func (w *us13World) escalated() {
	w.t.Helper()
	if f := w.failed.all(); f != "" {
		w.t.Fatalf("a fresh evaluation failed: %s", f)
	}
	if w.state() != "ESCALATING" || w.decided() != "INSUFFICIENT_EVIDENCE, ESCALATE" || strings.Contains(w.shown(), w.words.Cites) {
		w.t.Errorf("%s, decided %s, shown %s", w.state(), w.decided(), w.shown())
	}
	w.wroteNothing()
}
