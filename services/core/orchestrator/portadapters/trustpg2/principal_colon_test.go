package trustpg2_test

// TRU-25 (A1836; REQ-TRU-017, REQ-AUD-001; INV-12; A761): the Record's actor is <kind>:<id>, so a principal id with a colon cannot be recorded as an actor. The store refuses it with a typed error that the
// caller can tell from any other form error (ErrPrincipalColon, which is still an ErrRequestForm), never a quiet drop; nothing is stored or recorded. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func TestAnAnswerByAPrincipalWithAColonIsATypedRefusal(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	for _, approver := range []string{"prn:2", "approver:prn_2", ":prn_2", "prn_2:"} {
		_, err := w.a.Answer(reqCtx(t), answerAs(id, approver, confirm.Accept))
		if !errors.Is(err, trustpg2.ErrPrincipalColon) || !errors.Is(err, trustpg2.ErrRequestForm) {
			t.Errorf("approver %q: %v, want ErrPrincipalColon (an ErrRequestForm)", approver, err)
		}
	}
	// any other malformed id is the plain form error, not the typed one
	if _, err := w.a.Answer(reqCtx(t), answerAs(id, "a b", confirm.Accept)); !errors.Is(err, trustpg2.ErrRequestForm) || errors.Is(err, trustpg2.ErrPrincipalColon) {
		t.Errorf("a space: %v, want ErrRequestForm and not ErrPrincipalColon", err)
	}
	// the normal case is unchanged
	if _, err := w.a.Answer(reqCtx(t), answerAs(id, "prn_2", confirm.Accept)); err != nil {
		t.Errorf("a plain id: %v", err)
	}
	if n := w.rows(t, "confirmation_answer"); n != 1 {
		t.Errorf("%d answers stored, want only the plain id's", n)
	}
}

func TestANoteOfARefusalOfAPrincipalWithAColonIsATypedRefusalAndRecordsNothing(t *testing.T) {
	w := newReqWorld(t)
	id := w.openFor(t, "MAKER_CHECKER")
	for _, p := range []string{"a:b", "prn:2", ":x", "x:"} {
		rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, p))
		if rec || !errors.Is(err, trustpg2.ErrPrincipalColon) || !errors.Is(err, trustpg2.ErrRequestForm) {
			t.Errorf("principal %q: recorded %v, %v, want not recorded and ErrPrincipalColon", p, rec, err)
		}
	}
	if len(w.sink.refused) != 0 || w.rows(t, "confirmation_refusal_noted") != 0 {
		t.Errorf("%d events, %d marks for refusals that cannot be recorded", len(w.sink.refused), w.rows(t, "confirmation_refusal_noted"))
	}
	if rec, err := w.a.NoteRefusal(reqCtx(t), refusalOf(id, "prn_2")); err != nil || !rec {
		t.Errorf("the normal case: %v %v", rec, err)
	}
	// a colon in the kind is the plain form error
	in := refusalOf(id, "prn_3")
	in.PrincipalKind = "app:rover"
	if _, err := w.a.NoteRefusal(reqCtx(t), in); !errors.Is(err, trustpg2.ErrRequestForm) || errors.Is(err, trustpg2.ErrPrincipalColon) {
		t.Errorf("a kind with a colon: %v", err)
	}
}

func TestTheRecordEventsRefuseAPrincipalWithAColonWithTheTypedError(t *testing.T) {
	w := newReqWorld(t)
	ev := trustpg2.RecordEvents{Appender: w.realStore(t, true).Events.(trustpg2.RecordEvents).Appender}
	tx, err := w.a.Pool.Begin(reqCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(reqCtx(t)) }()
	err = ev.Received(reqCtx(t), tx, trustpg2.ReceivedEvent{TenantID: "ten_aa", CorrelationID: "corr_Rec1", RequestID: "cfr_01M7SKZC80VQY5M44C65C5T755", EventID: "cfe_01M7SKZC80835XXGVANDTJ6285", ApproverID: "prn:2", ApproverKind: "approver", Accepted: true})
	if !errors.Is(err, trustpg2.ErrPrincipalColon) {
		t.Errorf("Received: %v", err)
	}
	err = ev.Refused(reqCtx(t), tx, trustpg2.RefusedEvent{TenantID: "ten_aa", CorrelationID: "corr_Rec1", RequestID: "cfr_01M7SKZC80VQY5M44C65C5T755", PrincipalID: "prn:2", PrincipalKind: "approver", Reason: confirm.RefusalApproverNotEligible})
	if !errors.Is(err, trustpg2.ErrPrincipalColon) {
		t.Errorf("Refused: %v", err)
	}
}
