package trustpg2_test

// TRU-23 (REQ-TRU-017, REQ-TRU-009, REQ-AUD-001; SoT §39 approval invariants (a) and (c); INV-25, INV-03, INV-11; SYNTHETIC): the store is the second line behind the route. It refuses an answer
// by the request's own requester, resolves concurrent answers to one, and a crash between the approval and the grant leaves an approval and no grant. Real PostgreSQL, real tenant logins,
// real parallel goroutines.

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func (w *reqWorld) openFor(t *testing.T, requirement string) string {
	t.Helper()
	n := w.newReq("sha256:l1", time.Hour, "")
	n.Requirement = requirement
	id, err := w.a.Open(reqCtx(t), n)
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id)
	return id
}

func answerAs(id, approver string, response confirm.Response) trustpg2.AnswerInput {
	return trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: id, ApproverID: approver, Roles: []string{"approver", "reviewer"}, Response: response}
}

// (a) The requester answers nothing but a SELF request: not an ACCEPT, not a DECLINE, under MAKER_CHECKER or ROLE, and nothing is stored or recorded.
func TestTheRequesterCannotAnswerTheirOwnNonSelfRequestAndNothingIsRecorded(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:reviewer"} {
		for _, response := range []confirm.Response{confirm.Accept, confirm.Decline} {
			w := newReqWorld(t)
			id := w.openFor(t, requirement)
			if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_1", response)); !errors.Is(err, trustpg2.ErrSelfApproval) {
				t.Fatalf("%s %s by the requester: err = %v, want ErrSelfApproval", requirement, response, err)
			}
			if n := w.rows(t, "confirmation_answer"); n != 0 || len(w.sink.received) != 0 {
				t.Fatalf("%s %s: %d answers and %d CONFIRMATION_RECEIVED events after a refused self-approval, want none", requirement, response, n, len(w.sink.received))
			}
			// the refused answer did not use up the request: a different approver still answers it
			if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept)); err != nil {
				t.Fatalf("%s: a different approver after the refused self-approval: %v", requirement, err)
			}
		}
	}
}

// (a) SELF is the customer's own confirmation and stays the requester's answer.
func TestTheRequesterAnswersTheirOwnSelfRequest(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "SELF")
	if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_1", confirm.Accept)); err != nil {
		t.Fatalf("SELF by the requester: %v", err)
	}
	if n := w.rows(t, "confirmation_answer"); n != 1 || len(w.sink.received) != 1 {
		t.Fatalf("%d answers, %d events", n, len(w.sink.received))
	}
}

// (c) Many approvers answer one request at once, the requester among them: exactly one answer and one CONFIRMATION_RECEIVED, a conflict for every other approver, and the requester never wins.
func TestManyApproversAtOnceStoreOneAnswerAndTheRequesterNeverWins(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	approvers := []string{"prn_1", "prn_2", "prn_3", "prn_4", "prn_5", "prn_6", "prn_7", "prn_8"}
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, len(approvers))
	for i := range approvers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = w.a.Answer(reqCtx(t), answerAs(id, approvers[i], confirm.Accept))
		}()
	}
	close(start)
	wg.Wait()
	won, conflicts, self := 0, 0, 0
	for i, e := range errs {
		switch {
		case e == nil:
			won++
			if approvers[i] == "prn_1" {
				t.Fatalf("the requester won the race")
			}
		case errors.Is(e, trustpg2.ErrAlreadyAnswered):
			conflicts++
		case errors.Is(e, trustpg2.ErrSelfApproval):
			self++
		default:
			t.Fatalf("approver %s: unexpected error %v", approvers[i], e)
		}
	}
	if won != 1 || self != 1 || conflicts != len(approvers)-2 || w.rows(t, "confirmation_answer") != 1 || len(w.sink.received) != 1 {
		t.Fatalf("won %d, conflicts %d, self %d, answers %d, events %d; want 1, %d, 1, 1, 1", won, conflicts, self, w.rows(t, "confirmation_answer"), len(w.sink.received), len(approvers)-2)
	}
}

// (c) The same approver's accepts at once (a double click, a retry) are one answer and one event, the same event ID for every caller: the second is a no-op.
func TestTheSameApproversAcceptsAtOnceAreOneAnswerAndOneEvent(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	start := make(chan struct{})
	var wg sync.WaitGroup
	const n = 12
	events := make([]string, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			events[i], errs[i] = w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept))
		}()
	}
	close(start)
	wg.Wait()
	for i := range events {
		if errs[i] != nil || events[i] == "" || events[i] != events[0] {
			t.Fatalf("caller %d: %q %v, want the one event %q", i, events[i], errs[i], events[0])
		}
	}
	if w.rows(t, "confirmation_answer") != 1 || len(w.sink.received) != 1 {
		t.Fatalf("%d answers, %d events, want 1 and 1", w.rows(t, "confirmation_answer"), len(w.sink.received))
	}
}

// (c) An ACCEPT racing a DECLINE by another approver: one wins whichever is first, the other is a conflict, and what is stored is one of the two, never both.
func TestAnAcceptAndADeclineAtOnceStoreExactlyOne(t *testing.T) {
	for round := 0; round < 5; round++ {
		w := newReqWorld(t)
		id := w.openFor(t, "MAKER_CHECKER")
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make([]error, 2)
		in := []trustpg2.AnswerInput{answerAs(id, "prn_2", confirm.Accept), answerAs(id, "prn_3", confirm.Decline)}
		for i := range in {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = w.a.Answer(reqCtx(t), in[i])
			}()
		}
		close(start)
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("round %d: errors %v, want exactly one winner", round, errs)
		}
		var stored string
		if err := w.admin.QueryRow(reqCtx(t), `SELECT response FROM confirmation_answer`).Scan(&stored); err != nil || len(w.sink.received) != 1 || w.sink.received[0].Accepted != (stored == "ACCEPT") {
			t.Fatalf("round %d: stored %q (%v), %d events %+v: the event must say what was stored", round, stored, err, len(w.sink.received), w.sink.received)
		}
	}
}

// (c), (d) and the Record first: an approval that is recorded and then the process ends before the continuation leaves an approval and NO grant, no resolution and no spend. The replay of the
// approval after the restart returns the same event and records nothing more; nothing was dispatched, because nothing could be.
func TestAnApprovalWithNoContinuationLeavesNoGrantAndAReplayAddsNothing(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	ev, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"decision_grant", "confirmation_resolution", "confirmation_spend", "decision_record"} {
		if n := w.rows(t, table); n != 0 {
			t.Fatalf("%s holds %d rows after an approval alone: an approval is not permission to dispatch", table, n)
		}
	}
	again, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept))
	if err != nil || again != ev || w.rows(t, "confirmation_answer") != 1 || len(w.sink.received) != 1 {
		t.Fatalf("replay after the restart: %q %v, %d answers, %d events", again, err, w.rows(t, "confirmation_answer"), len(w.sink.received))
	}
}

// The Record first for an approval: if the append fails, the approval is not stored, so no grant can ever rest on an approval the Record does not hold.
func TestAnApprovalTheRecordRefusedIsNotStored(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	w.sink.fail = true
	if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept)); err == nil {
		t.Fatal("an approval was stored although the Record refused the append")
	}
	if n := w.rows(t, "confirmation_answer"); n != 0 {
		t.Fatalf("%d answers stored after a refused append", n)
	}
	w.sink.fail = false
	if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept)); err != nil {
		t.Fatalf("the approval after the Record recovered: %v", err)
	}
}
