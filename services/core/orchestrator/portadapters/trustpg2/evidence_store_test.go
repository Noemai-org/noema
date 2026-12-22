package trustpg2_test

// TRU-15 (A1774, A832; REQ-TRU-009, INV-25, INV-11): the store reads what the approval-evidence check needs with the request (when the database made it, and the decision its packet names),
// keeps the approval token's once-only id unique per tenant, and maps a reuse to a typed error. Real PostgreSQL, real tenant logins. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func TestLookupReadsTheTimeOfTheRequestAndTheDecisionOfItsPacket(t *testing.T) {
	w := newReqWorld(t)
	id, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := w.a.Lookup(reqCtx(t), "ten_aa", id)
	if err != nil || !ok || got.DecisionID != "" {
		t.Fatalf("a request with no packet: %+v ok=%v err=%v, want no decision", got, ok, err)
	}
	var skew float64
	if err := w.admin.QueryRow(reqCtx(t), `SELECT abs(extract(epoch FROM now() - requested_at)) FROM confirmation_request WHERE confirmation_request_id = $1`, id).Scan(&skew); err != nil || skew > 60 {
		t.Fatalf("requested_at is %vs from the database clock (%v)", skew, err)
	}
	var read float64
	if err := w.admin.QueryRow(reqCtx(t), `SELECT abs(extract(epoch FROM requested_at - $1::timestamptz)) FROM confirmation_request WHERE confirmation_request_id = $2`, got.RequestedAt, id).Scan(&read); err != nil || got.RequestedAt.IsZero() || read > 0.001 {
		t.Fatalf("RequestedAt = %v is %vs from the stored requested_at (%v)", got.RequestedAt, read, err)
	}
	w.packet(t, id)
	got, ok, err = w.a.Lookup(reqCtx(t), "ten_aa", id)
	if err != nil || !ok || got.DecisionID != "dec_9F1" {
		t.Fatalf("a request with a packet: %+v ok=%v err=%v, want decision dec_9F1", got, ok, err)
	}
}

func TestAnApprovalTokensOnceOnlyIDApprovesOneRequest(t *testing.T) {
	w := newReqWorld(t)
	first, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, first)
	in := trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: first, ApproverID: "prn_2", Roles: []string{"approver"}, Response: confirm.Accept, ApprovalJTI: "jti_synth01"}
	ev1, err := w.a.Answer(reqCtx(t), in)
	if err != nil {
		t.Fatal(err)
	}
	if ev2, err := w.a.Answer(reqCtx(t), in); err != nil || ev2 != ev1 {
		t.Fatalf("the identical ACCEPT with the same token again: %q %v, want the stored result %q", ev2, err, ev1)
	}
	second, err := w.a.Open(reqCtx(t), w.newReq("sha256:e2", time.Hour, first)) // an ACCEPT whose binding changed: a new request of the same action
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, second)
	in.RequestID = second
	if _, err := w.a.Answer(reqCtx(t), in); !errors.Is(err, trustpg2.ErrApprovalReplayed) {
		t.Fatalf("the same token on another request: %v, want ErrApprovalReplayed", err)
	}
	if n := w.rows(t, "confirmation_answer"); n != 1 || len(w.sink.received) != 1 {
		t.Fatalf("%d answers, %d CONFIRMATION_RECEIVED events, want 1 and 1: a replayed token records nothing", n, len(w.sink.received))
	}
	in.ApprovalJTI = "jti_synth02"
	if _, err := w.a.Answer(reqCtx(t), in); err != nil {
		t.Fatalf("a token with another once-only id: %v", err)
	}
}

func TestAnAnswerWithNoApprovalIDNeverCollides(t *testing.T) {
	w := newReqWorld(t)
	first, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, first)
	in := trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: first, ApproverID: "prn_2", Roles: []string{"approver"}, Response: confirm.Accept}
	if _, err := w.a.Answer(reqCtx(t), in); err != nil {
		t.Fatal(err)
	}
	second, err := w.a.Open(reqCtx(t), w.newReq("sha256:e2", time.Hour, first))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, second)
	in.RequestID = second
	if _, err := w.a.Answer(reqCtx(t), in); err != nil {
		t.Fatalf("two answers with no once-only id: %v", err)
	}
}
