package main

// TRU-07, US-18 (REQ-TRU-009, INV-03, INV-12, INV-17, INV-25; A897, A1597, A1967): the variants of a confirmation that must not act: with no words for the refusal, replayed, expired, another person's,
// and two at once; and what the packet of the pack's own confirmation shows. They run over the rig of us18_rig_test.go. All data is SYNTHETIC.

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func us18PackTerms(t *testing.T) trustport.ConfirmationPolicy {
	t.Helper()
	terms, err := newPackConfirmationPolicy(workItemsIn(t).Pack.WithPacketLabels(us18Labels(t)), us18TTL)
	if err != nil {
		t.Fatal(err)
	}
	return us18OwnTerms{ConfirmationPolicy: terms, write: tstComplaint}
}

// shortTerms is us18Terms with the shortest expiry Trust takes, so a test can let a request expire by the database's own clock.
type shortTerms struct{ us18Terms }

func (s shortTerms) Terms(ctx context.Context, a intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	out, err := s.us18Terms.Terms(ctx, a)
	out.ExpiresIn = time.Second
	return out, err
}

// A pack that holds no sentence for the refusal tells the person nothing it did not approve: the run still ends REJECTED and the machine reasons are on the Record (A1967, fail closed).
func TestUS18ARefusedAcceptWithNoPackTextShowsNothingAndRecordsItsReasons(t *testing.T) {
	t.Parallel()
	w := newUS18WorldWith(t, us18Terms{}, true)
	id := w.ask()
	w.seal("BB2", us18Pack.After)
	w.accept(id)
	if len(w.failures) != 0 || len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" || w.results[0].Answer != "" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED with no text", w.results, w.failures)
	}
	if got := w.results[0].ReasonCodes; len(got) != 1 || got[0] != "NOT_AUTHORIZED" {
		t.Errorf("the result gives the reasons %v, want NOT_AUTHORIZED", got)
	}
	if n := w.count(`SELECT count(*) FROM decision_record WHERE outcome = 'REJECT' AND confirmation_request_id = $1 AND json->'reason_codes' = '["NOT_AUTHORIZED"]'`, id); n != 1 {
		t.Errorf("%d REJECT decisions with the reason NOT_AUTHORIZED, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT' AND object_ref = $1 AND payload->>'refusal_reason' = 'CONFIRMATION_BINDING_MISMATCH'`, id); n != 1 {
		t.Errorf("%d refusals with their reason, want 1", n)
	}
	w.nothingWritten()
}

// The packet of the pack's own confirmation shows the exact action: the capability, what it means, the target (masked) and what follows, with no amount; and the ACCEPT given for it acts once.
func TestUS18ThePacksOwnConfirmationShowsTheExactActionAndActsOnce(t *testing.T) {
	t.Parallel()
	w := newUS18World(t, us18PackTerms(t))
	id := w.ask()
	var capability, summary, target, approve string
	var amount bool
	if err := w.admin.QueryRow(deadline(t), `SELECT packet_json::jsonb#>>'{action,capability_id}', packet_json::jsonb#>>'{action,summary}', packet_json::jsonb#>>'{action,target}', packet_json::jsonb#>>'{next_step,on_approve}', packet_json::jsonb ? 'value'
		FROM approval_packet WHERE tenant_id = $1 AND confirmation_request_id = $2`, confTenant, id).Scan(&capability, &summary, &target, &approve, &amount); err != nil {
		t.Fatalf("the packet of the request: %v", err)
	}
	if capability != tstComplaint || summary == "" || !strings.HasPrefix(target, strings.SplitN(us18Pack.Target, ":", 2)[0]) || approve == "" || amount {
		t.Errorf("the packet shows %q, %q, %q, %q, amount %v; want the exact action and no amount", capability, summary, target, approve, amount)
	}
	w.seal("BB2", us18Pack.Before)
	w.accept(id)
	if w.executed != 1 || w.events("GRANT_ISSUED") != 1 {
		t.Fatalf("executions %d, grants %d, failures %v; want one of each", w.executed, w.events("GRANT_ISSUED"), w.failures)
	}
	w.accept(id) // the used ACCEPT is replayed
	if w.executed != 1 || w.events("GRANT_ISSUED") != 1 || w.events("CONFIRMATION_RECEIVED") != 1 {
		t.Errorf("after the replay: executions %d, grants %d, answers %d; want one of each", w.executed, w.events("GRANT_ISSUED"), w.events("CONFIRMATION_RECEIVED"))
	}
	w.chainVerifies()
}

// A late ACCEPT of the pack's own confirmation is refused like any other and the person is told why.
func TestUS18ALateAcceptOfThePacksOwnConfirmationIsRefusedAndExplained(t *testing.T) {
	t.Parallel()
	w := newUS18World(t, us18PackTerms(t))
	id := w.ask()
	w.seal("BB2", us18Pack.After)
	w.accept(id)
	if len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" || w.results[0].Answer == "" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED with a reason", w.results, w.failures)
	}
	if n := w.events("EXPLANATION_RENDERED"); n != 1 {
		t.Errorf("%d EXPLANATION_RENDERED events, want 1: what the person is told is on the Record", n)
	}
	w.nothingWritten()
	w.chainVerifies()
}

func (w *us18World) post(user, id string) int {
	return confPost(w.h, confToken(w.iss, session.RoleEndUser, user), "/v1/confirmations/"+id, confAnswer(id, "ACCEPT")).Code
}

func TestUS18AnotherPersonsAcceptIsRefusedAndLeavesTheRequestOpen(t *testing.T) {
	t.Parallel()
	w := newUS18World(t, us18PackTerms(t))
	id := w.ask()
	if code := w.post("usr_US18BB", id); code != http.StatusForbidden {
		t.Fatalf("another person's ACCEPT: %d, want 403", code)
	}
	w.cont.wg.Wait()
	if w.events("CONFIRMATION_RECEIVED") != 0 || len(w.results) != 0 {
		t.Errorf("%d answers, %d runs; want none", w.events("CONFIRMATION_RECEIVED"), len(w.results))
	}
	w.nothingWritten()
	w.seal("BB2", us18Pack.Before)
	w.accept(id) // the requester can still answer
	if w.executed != 1 {
		t.Errorf("the requester's own ACCEPT reached the Executor %d times, want once", w.executed)
	}
}

func TestUS18AnExpiredRequestTakesNoAccept(t *testing.T) {
	t.Parallel()
	w := newUS18World(t, shortTerms{})
	id := w.ask()
	expired := false
	for range 200 { // the database's own clock decides (A612); the bound is 20 seconds
		if expired = w.count(`SELECT count(*) FROM confirmation_request WHERE confirmation_request_id = $1 AND expires_at <= clock_timestamp()`, id) == 1; expired {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !expired {
		t.Fatal("the request did not expire by the database's clock")
	}
	if code := w.post(us18User, id); code != http.StatusConflict {
		t.Fatalf("an ACCEPT of an expired request: %d, want 409", code)
	}
	w.cont.wg.Wait()
	if w.events("CONFIRMATION_RECEIVED") != 0 || len(w.results) != 0 {
		t.Errorf("%d answers, %d runs; want none", w.events("CONFIRMATION_RECEIVED"), len(w.results))
	}
	w.nothingWritten()
}

// Two ACCEPTs of one request at once, over facts that did not change: one answer, one grant, one execution.
func TestUS18TwoAcceptsAtOnceActOnce(t *testing.T) {
	t.Parallel()
	w := newUS18World(t, us18PackTerms(t))
	id := w.ask()
	w.seal("BB2", us18Pack.Before)
	w.clk.Advance(20 * time.Second)
	start := make(chan struct{})
	codes := make([]int, 4)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = w.post(us18User, id)
		}()
	}
	close(start)
	wg.Wait()
	w.cont.wg.Wait()
	for _, c := range codes {
		if c != http.StatusAccepted {
			t.Errorf("status %d, want 202 for the same person's same answer", c)
		}
	}
	if w.executed != 1 || w.count(`SELECT count(*) FROM decision_grant`) != 1 || w.events("CONFIRMATION_RECEIVED") != 1 {
		t.Errorf("executions %d, grants %d, answers %d; want one of each", w.executed, w.count(`SELECT count(*) FROM decision_grant`), w.events("CONFIRMATION_RECEIVED"))
	}
	w.chainVerifies()
}
