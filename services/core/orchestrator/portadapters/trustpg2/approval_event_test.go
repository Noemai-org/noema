package trustpg2_test

// TRU-15 (REQ-TRU-009, INV-12, INV-25, EC-E16): the evidence of an approval is stored with the answer or not at all. SYNTHETIC facts and keys; a real PostgreSQL and the real appender.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

func TestAnApprovalIsStoredWithItsSignedEvidenceOrNotAtAll(t *testing.T) {
	w := newReqWorld(t)
	id, err := w.a.Open(reqCtx(t), w.recReq("sha256:r1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id)
	var binding string
	if err := w.admin.QueryRow(reqCtx(t), `SELECT binding_hash FROM confirmation_request WHERE confirmation_request_id = $1`, id).Scan(&binding); err != nil {
		t.Fatal(err)
	}
	unsigned := w.realStore(t, true)
	store := unsigned
	ev := store.Events.(trustpg2.RecordEvents)
	ev.Signer = granttest.New(t, "trustpg2")
	store.Events = ev
	answer := func(change func(*trustpg2.AnswerInput)) trustpg2.AnswerInput {
		in := trustpg2.AnswerInput{TenantID: "ten_aa", RequestID: id, ApproverID: "prn_2", ApproverKind: "approver", Roles: []string{"approver"}, Response: confirm.Accept, ApprovalJTI: "jti_1",
			Approval: &confirm.ApprovalFacts{Method: []string{"hwk"}, AuthenticatedAt: w.clk.Now(), Channel: "synthetic_channel", BindingHash: binding}}
		change(&in)
		return in
	}
	if _, err := unsigned.Answer(reqCtx(t), answer(func(*trustpg2.AnswerInput) {})); !errors.Is(err, trustpg2.ErrNoApprovalSigner) {
		t.Errorf("no signer: got %v, want ErrNoApprovalSigner", err)
	}
	for name, c := range map[string]struct {
		change func(*trustpg2.AnswerInput)
		want   error
	}{
		"evidence for another action":    {func(a *trustpg2.AnswerInput) { a.Approval.BindingHash = "sha256:" + strings.Repeat("0", 64) }, trustpg2.ErrRequestConflict},
		"no method":                      {func(a *trustpg2.AnswerInput) { a.Approval.Method = nil }, trustpg2.ErrRequestForm},
		"a method twice":                 {func(a *trustpg2.AnswerInput) { a.Approval.Method = []string{"hwk", "hwk"} }, trustpg2.ErrRequestForm},
		"a method that is text":          {func(a *trustpg2.AnswerInput) { a.Approval.Method = []string{"a key"} }, trustpg2.ErrRequestForm},
		"no time":                        {func(a *trustpg2.AnswerInput) { a.Approval.AuthenticatedAt = time.Time{} }, trustpg2.ErrRequestForm},
		"no channel":                     {func(a *trustpg2.AnswerInput) { a.Approval.Channel = "" }, trustpg2.ErrRequestForm},
		"no once-only id":                {func(a *trustpg2.AnswerInput) { a.ApprovalJTI = "" }, trustpg2.ErrRequestForm},
		"a once-only id and no evidence": {func(a *trustpg2.AnswerInput) { a.Approval = nil }, trustpg2.ErrRequestForm},
		"a decline with evidence":        {func(a *trustpg2.AnswerInput) { a.Response = confirm.Decline }, trustpg2.ErrRequestForm},
	} {
		if _, err := store.Answer(reqCtx(t), answer(c.change)); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if n, got := w.rows(t, "confirmation_answer"), w.recorded(t); n != 0 || len(got) != 0 {
		t.Fatalf("%d answers and %d events after refusals, want none", n, len(got))
	}
	for range 2 { // the approver's own identical retry is the stored answer, with no second event
		if _, err := store.Answer(reqCtx(t), answer(func(*trustpg2.AnswerInput) {})); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.recorded(t); len(got) != 1 || !strings.Contains(got[0].payload, `"approval"`) || !strings.Contains(got[0].payload, granttest.NewestID) {
		t.Fatalf("Record events = %+v, want one with signed evidence", got)
	}
	var correlation string
	if err := w.admin.QueryRow(reqCtx(t), `SELECT correlation_id FROM record_event WHERE tenant_id = 'ten_aa' AND payload ? 'approval'`).Scan(&correlation); err != nil {
		t.Fatal(err)
	}
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", "ten_aa")
	res, err := reconstruct.BuildWith(reqCtx(t), reader, "ten_aa", correlation, reconstruct.Options{Payloads: true})
	// The audit reader serves what Trust's own signer wrote, whole: its key ID is one the contract allows (record-event.v4 minor 4.14).
	if err != nil || res.Dropped != 0 || res.Omitted != 0 || !strings.Contains(string(res.Body), granttest.NewestID) {
		t.Fatalf("the reconstruction of a signed approval: %v, dropped %d, omitted %d\n%s", err, res.Dropped, res.Omitted, res.Body)
	}
}
