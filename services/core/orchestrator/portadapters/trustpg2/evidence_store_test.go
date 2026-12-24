package trustpg2_test

// TRU-15 (A1774, A832; REQ-TRU-009, INV-25, INV-11): the store reads what the approval-evidence check needs with the request (when the database made it, and the decision its packet names),
// keeps the approval token's once-only id unique per tenant, and maps a reuse to a typed error. Real PostgreSQL, real tenant logins. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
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

// approval is SYNTHETIC evidence over the action of the request, the form the approval gate hands on.
func (w *reqWorld) approval(t *testing.T, requestID string) *confirm.ApprovalFacts {
	t.Helper()
	var binding string
	if err := w.admin.QueryRow(reqCtx(t), `SELECT binding_hash FROM confirmation_request WHERE confirmation_request_id = $1`, requestID).Scan(&binding); err != nil {
		t.Fatal(err)
	}
	return &confirm.ApprovalFacts{Method: []string{"hwk"}, AuthenticatedAt: w.clk.Now(), Channel: "synthetic_channel", BindingHash: binding}
}

func TestAnApprovalTokensOnceOnlyIDApprovesOneRequest(t *testing.T) {
	w := newReqWorld(t)
	first, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, first)
	in := trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: first, ApproverID: "prn_2", Roles: []string{"approver"}, Response: confirm.Accept, ApprovalJTI: "jti_synth01", Approval: w.approval(t, first)}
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
	in.RequestID, in.Approval = second, w.approval(t, second)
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

// A832: the once-only id is unique PER TENANT (UNIQUE (tenant_id, approval_jti)): another tenant's approval that carries the same id is a different token and is not a replay. A key without the
// tenant would let one tenant's token refuse another's, which is a cross-tenant effect (INV-11).
func TestTheSameOnceOnlyIDInAnotherTenantIsNotAReplay(t *testing.T) {
	w := newReqWorld(t)
	a, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, a)
	nb := w.newReq("sha256:e1", time.Hour, "")
	nb.TenantID = "ten_bb"
	b, err := w.b.Open(reqCtx(t), nb)
	if err != nil {
		t.Fatal(err)
	}
	if err := testpg.StorePacket(reqCtx(t), w.admin, w.b.Pool, "ten_bb", b); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		s      trustpg2.Requests
		tenant string
		id     string
	}{{w.a, "ten_aa", a}, {w.b, "ten_bb", b}} {
		in := trustpg2.AnswerInput{TenantID: c.tenant, ApproverKind: "approver", RequestID: c.id, ApproverID: "prn_2", Roles: []string{"approver"}, Response: confirm.Accept, ApprovalJTI: "jti_synth01", Approval: w.approval(t, c.id)}
		if _, err := c.s.Answer(reqCtx(t), in); err != nil {
			t.Fatalf("tenant %s with the same once-only id as another tenant's: %v", c.tenant, err)
		}
	}
	if n := w.rows(t, "confirmation_answer"); n != 2 {
		t.Fatalf("%d answers, want one in each tenant", n)
	}
}
