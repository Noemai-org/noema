package main

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The ledger of the transaction, before and after the reversal posts: the original debit is marked REVERSED and a REVERSAL entry is added, the two entries the ledger ports give. SYNTHETIC.
var (
	us18Debit    = map[string]any{"entry_type": "DEBIT", "posting_status": "POSTED"}
	us18Reversed = []map[string]any{{"entry_type": "DEBIT", "posting_status": "REVERSED"}, {"entry_type": "REVERSAL", "posting_status": "POSTED"}}
)

// ask runs the customer's turn to its CONFIRM and returns the request the customer is asked to answer.
func (w *us18World) ask() string {
	w.t.Helper()
	w.seal("AA1", us18Debit)
	res, err := w.run.RunWrite(deadline(w.t), us18Session, us18Turn)
	if err != nil || res.Investigation.State != "AWAITING_CONFIRMATION" {
		w.t.Fatalf("the first evaluation: %+v, %v; want AWAITING_CONFIRMATION", res, err)
	}
	var id string
	if err := w.admin.QueryRow(deadline(w.t), `SELECT confirmation_request_id FROM confirmation_request WHERE tenant_id = $1 AND intent_id = $2`, confTenant, us18Intent).Scan(&id); err != nil {
		w.t.Fatalf("the one open request: %v", err)
	}
	if w.events("CONFIRMATION_REQUESTED") != 1 || w.count(`SELECT count(*) FROM decision_grant`) != 0 {
		w.t.Fatal("a CONFIRM records one request and no grant")
	}
	return id
}

// accept posts the customer's ACCEPT of the request to the route and returns when the continuation it started has ended.
func (w *us18World) accept(id string) {
	w.t.Helper()
	w.clk.Advance(20 * time.Second)
	rec := confPost(w.h, confToken(w.iss, session.RoleEndUser, us18User), "/v1/confirmations/"+id, confAnswer(id, "ACCEPT"))
	if rec.Code != http.StatusAccepted {
		w.t.Fatalf("the ACCEPT: %d %s", rec.Code, rec.Body.String())
	}
	w.cont.wg.Wait()
}

func (w *us18World) chainVerifies() {
	w.t.Helper()
	if n, err := chain.Verify(deadline(w.t), w.admin, confTenant); err != nil || n == 0 {
		w.t.Errorf("the Record does not verify: %d events, %v", n, err)
	}
}

// US-18 (REQ-TRU-009, INV-03, INV-17, INV-25, EC-E16; A897): the customer's ACCEPT was given for a state that a reversal has since changed. The answer is recorded; the fresh decision is a REJECT that
// names the old request, with one SECURITY_EVENT; there is no grant and no dispatch, and the same ACCEPT again changes nothing.
func TestUS18AnAcceptGivenBeforeAReversalGivesNoGrantNoDispatchAndARecordedRefusal(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	id := w.ask()
	w.seal("BB2", us18Reversed...)
	w.accept(id)

	if len(w.failures) != 0 || len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED", w.results, w.failures)
	}
	if n := w.count(`SELECT count(*) FROM decision_record WHERE tenant_id = $1 AND outcome = 'REJECT' AND confirmation_request_id = $2`, confTenant, id); n != 1 {
		t.Errorf("%d REJECT decisions name the old request, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND object_ref = $2 AND body->>'kind' = 'CONFIRMATION_REFUSED'`, confTenant, id); n != 1 {
		t.Errorf("%d CONFIRMATION_REFUSED security events, want 1", n)
	}
	w.nothingWritten()
	if n := w.events("CONFIRMATION_RECEIVED"); n != 1 {
		t.Errorf("%d CONFIRMATION_RECEIVED events, want 1: the answer itself is a fact", n)
	}
	if n := w.count(`SELECT count(*) FROM confirmation_request WHERE tenant_id = $1`, confTenant); n != 1 {
		t.Errorf("%d confirmation requests, want 1: a refused ACCEPT opens no new one (A897)", n)
	}
	w.chainVerifies()

	before := w.count(`SELECT count(*) FROM record_event`)
	w.accept(id) // the client's retry
	if n := w.count(`SELECT count(*) FROM record_event`); n != before {
		t.Errorf("the same ACCEPT again added %d events, want none", n-before)
	}
	if len(w.results) != 2 || len(w.failures) != 0 {
		t.Errorf("the same ACCEPT again: %d continuations, failures %v; want one more that finds nothing to do", len(w.results), w.failures)
	}
	w.nothingWritten()
}

// nothingWritten says no grant exists and nothing was dispatched, in the tables, in the Record and at the Executor.
func (w *us18World) nothingWritten() {
	w.t.Helper()
	if n := w.count(`SELECT count(*) FROM decision_grant`); n != 0 {
		w.t.Errorf("%d grants, want none (INV-03)", n)
	}
	for _, kind := range []string{"GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if n := w.events(kind); n != 0 {
			w.t.Errorf("%d %s events, want none", n, kind)
		}
	}
	if w.executed != 0 || w.verify != 0 {
		w.t.Errorf("the Executor was called %d times and the Verifier %d, want never", w.executed, w.verify)
	}
}

// The control of US-18: the evidence is read again under new IDs and says the same, so the same ACCEPT gives one ALLOW, one grant and one call of the Executor. Without it the test above could pass
// on a rig that never grants anything.
func TestUS18TheSameAcceptOverUnchangedEvidenceIsGrantedOnce(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	id := w.ask()
	w.seal("BB2", us18Debit)
	w.accept(id)
	if len(w.failures) != 1 || !errors.Is(w.failures[0], errUS18Executed) || w.executed != 1 {
		t.Fatalf("failures %v, executions %d; want the run to reach the Executor once", w.failures, w.executed)
	}
	if g, e := w.count(`SELECT count(*) FROM decision_grant WHERE tenant_id = $1`, confTenant), w.events("GRANT_ISSUED"); g != 1 || e != 1 {
		t.Errorf("%d grants, %d GRANT_ISSUED events; want one of each", g, e)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND body->>'kind' = 'CONFIRMATION_REFUSED'`, confTenant); n != 0 {
		t.Errorf("%d refusals over unchanged evidence, want none", n)
	}
	w.chainVerifies()
}
