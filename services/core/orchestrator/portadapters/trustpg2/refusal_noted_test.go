package trustpg2_test

// TRU-24 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12, INV-25; A1789, A1787; SYNTHETIC): a refusal of the confirmation route that is attributable to a verified principal (a self-approval, an ineligible
// approver, an approver not in force) is recorded at most once for each principal and request: SECURITY_EVENT CONFIRMATION_REFUSED, an existing kind, in the same transaction as the mark that
// keeps it once. A request the tenant does not hold is not recorded at all. An answer made on a SYNTHETIC standing source carries the label.

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func refusalOf(id, principal string) trustpg2.RefusalInput {
	return trustpg2.RefusalInput{TenantID: "ten_aa", RequestID: id, PrincipalID: principal, PrincipalKind: "approver", Reason: confirm.RefusalApproverNotEligible}
}

func TestARefusalIsRecordedOncePerPrincipalAndRequest(t *testing.T) { // A1789
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	for i := 0; i < 5; i++ {
		rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2"))
		if err != nil || rec != (i == 0) {
			t.Fatalf("attempt %d: recorded %v, %v", i, rec, err)
		}
	}
	if len(w.sink.refused) != 1 || w.sink.refused[0].PrincipalID != "prn_2" || w.sink.refused[0].RequestID != id || w.sink.refused[0].CorrelationID != "cor_1" || w.sink.refused[0].Reason != confirm.RefusalApproverNotEligible {
		t.Fatalf("events: %+v", w.sink.refused)
	}
	// another principal on the same request, and the same principal on another request, are each noted once
	if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_3")); err != nil || !rec {
		t.Fatalf("another principal: %v %v", rec, err)
	}
	n2 := w.newReq("sha256:l2", time.Hour, "")
	n2.IntentID = "int_2" // another action
	id2, err := w.a.Open(reqCtx(t), n2)
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id2)
	if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id2, "prn_2")); err != nil || !rec {
		t.Fatalf("another request: %v %v", rec, err)
	}
	if len(w.sink.refused) != 3 || w.rows(t, "confirmation_refusal_noted") != 3 {
		t.Fatalf("%d events, %d marks", len(w.sink.refused), w.rows(t, "confirmation_refusal_noted"))
	}
}

func TestAConcurrentFloodOfRefusalsIsOneEvent(t *testing.T) { // A1789: not one Record line per attempt
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	recorded := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2")); err == nil && rec {
				mu.Lock()
				recorded++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if recorded != 1 || len(w.sink.refused) != 1 {
		t.Fatalf("recorded %d, events %d", recorded, len(w.sink.refused))
	}
}

func TestARefusalForARequestTheTenantDoesNotHoldIsNotRecorded(t *testing.T) { // REQ-SEC-004: no Record line for a guess
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf("cfr_unknown1", "prn_2")); err != nil || rec {
		t.Fatalf("unknown request: %v %v", rec, err)
	}
	in := refusalOf(id, "prn_2")
	in.TenantID = "ten_bb"
	if rec, err := w.b.NoteRefusal(reqCtx(t), in); err != nil || rec { // tenant B's login, tenant A's request
		t.Fatalf("another tenant's request: %v %v", rec, err)
	}
	if rec, _ := w.a.NoteRefusal(reqCtx(t), in); rec { // tenant B named on tenant A's login
		t.Fatal("a refusal for another tenant through this tenant's login")
	}
	if len(w.sink.refused) != 0 || w.rows(t, "confirmation_refusal_noted") != 0 {
		t.Fatalf("%d events, %d marks", len(w.sink.refused), w.rows(t, "confirmation_refusal_noted"))
	}
}

func TestAFailedAppendLeavesNoMarkSoTheRefusalIsRecordedOnTheNextAttempt(t *testing.T) { // EC-E16
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	w.sink.fail = true
	if _, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2")); err == nil {
		t.Fatal("recorded with no Record event")
	}
	if w.rows(t, "confirmation_refusal_noted") != 0 {
		t.Fatal("a mark was left")
	}
	w.sink.fail = false
	if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2")); err != nil || !rec {
		t.Fatalf("%v %v", rec, err)
	}
}

func TestARefusalInputOutOfFormIsRefused(t *testing.T) { // INV-12
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	for name, mut := range map[string]func(*trustpg2.RefusalInput){
		"no tenant":      func(r *trustpg2.RefusalInput) { r.TenantID = "" },
		"bad request":    func(r *trustpg2.RefusalInput) { r.RequestID = "x" },
		"no principal":   func(r *trustpg2.RefusalInput) { r.PrincipalID = "" },
		"a colon":        func(r *trustpg2.RefusalInput) { r.PrincipalID = "a:b" },
		"a kind in caps": func(r *trustpg2.RefusalInput) { r.PrincipalKind = "Approver" },
		"another reason": func(r *trustpg2.RefusalInput) { r.Reason = "ANYTHING" },
		"no reason":      func(r *trustpg2.RefusalInput) { r.Reason = "" },
	} {
		in := refusalOf(id, "prn_2")
		mut(&in)
		if _, err := w.a.NoteRefusal(reqCtx(t), in); !errors.Is(err, trustpg2.ErrRequestForm) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The real appender writes SECURITY_EVENT with the kind CONFIRMATION_REFUSED, the actor the principal with the kind the session gave, about the request.
func TestTheRefusalIsASecurityEventOfTheExistingKind(t *testing.T) { // A1789: no kind is invented
	w := newReqWorld(t)
	id, err := w.a.Open(reqCtx(t), w.recReq("sha256:r1", 3600e9, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id)
	store := w.realStore(t, true)
	if rec, err := store.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2")); err != nil || !rec {
		t.Fatalf("%v %v", rec, err)
	}
	var et, kind, actor, obj, by, payload string
	if err := w.admin.QueryRow(reqCtx(t), `SELECT event_type, coalesce(body->>'kind', ''), actor, coalesce(object_ref, ''), written_by, payload::text FROM record_event WHERE event_type = 'SECURITY_EVENT'`).
		Scan(&et, &kind, &actor, &obj, &by, &payload); err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	_ = json.Unmarshal([]byte(payload), &p)
	if kind != "CONFIRMATION_REFUSED" || actor != "approver:prn_2" || obj != id || by != "core-trust" || p["confirmation_request_id"] != id || p["refusal_reason"] != confirm.RefusalApproverNotEligible {
		t.Fatalf("%s %s %s %s %s %s", et, kind, actor, obj, by, payload)
	}
}

// A1787: an answer given on a synthetic standing source says so in the Record; one given on a real source carries no label.
func TestAnAnswerOnASyntheticStandingSourceCarriesTheLabel(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	in := answerAs(id, "prn_2", confirm.Accept)
	in.StandingLabel = "revocation not tested against a real source"
	if _, err := w.a.Answer(reqCtx(t), in); err != nil {
		t.Fatal(err)
	}
	if len(w.sink.received) != 1 || w.sink.received[0].StandingLabel != in.StandingLabel {
		t.Fatalf("%+v", w.sink.received)
	}
	n3 := w.recReq("sha256:r2", 3600e9, "")
	n3.IntentID = "int_3"
	id2, err := w.a.Open(reqCtx(t), n3)
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id2)
	store := w.realStore(t, true)
	in2 := answerAs(id2, "prn_2", confirm.Accept)
	in2.StandingLabel = in.StandingLabel
	if _, err := store.Answer(reqCtx(t), in2); err != nil {
		t.Fatal(err)
	}
	got := w.recorded(t)
	var p map[string]any
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	_ = json.Unmarshal([]byte(got[0].payload), &p)
	if p["standing_source_label"] != in.StandingLabel {
		t.Fatalf("payload %s", got[0].payload)
	}
	in3 := answerAs(id, "prn_2", confirm.Accept) // a replay: no new event
	if _, err := w.a.Answer(reqCtx(t), in3); err != nil || len(w.sink.received) != 1 {
		t.Fatalf("%v %d", err, len(w.sink.received))
	}
}
