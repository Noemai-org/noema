package trustpg2_test

// SEC-21-1b (A2276; REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12, INV-25; SoT §47.4, F-5). Written before the store checks a signature: an answer is stored only for a request whose
// signature, kept in the row, verifies against the body rebuilt from the row (tenant, request id, binding hash, packet hash, capability, requirement, expiry). A request with no signature (also
// one written before the migration), a signature over another body (a changed packet hash, a swapped request id, another capability, requirement or expiry), a signature of a key Trust does not
// hold, and a store with no verifier all refuse the answer, store nothing, and are recorded as a CONFIRMATION_REFUSED of reason CONFIRMATION_BINDING_MISMATCH, once for each principal and request.
// Real PostgreSQL. SYNTHETIC keys and data.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

type sigWorld struct {
	*reqWorld
	keys *granttest.Keys
}

// newSigWorld is a world whose store verifies request signatures with Trust's keys and whose requests are signed by them (the signer is NewRequest.Signer).
func newSigWorld(t *testing.T) *sigWorld {
	t.Helper()
	w := newReqWorld(t)
	return &sigWorld{reqWorld: w, keys: w.keys}
}

func (w *sigWorld) open(t *testing.T, n trustpg2.NewRequest) string {
	t.Helper()
	id, err := w.a.Open(reqCtx(t), n)
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, id)
	return id
}

func (w *sigWorld) answer(t *testing.T, id, approver string) error {
	t.Helper()
	_, err := w.a.Answer(reqCtx(t), trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: id, ApproverID: approver, Roles: []string{"reviewer"}, Response: confirm.Accept})
	return err
}

func TestAnAnswerToASignedRequestIsStored(t *testing.T) {
	w := newSigWorld(t)
	id := w.open(t, w.newReq("sha256:l1", time.Hour, ""))
	if err := w.answer(t, id, "prn_2"); err != nil {
		t.Fatalf("an answer to a signed request: %v", err)
	}
	if n := w.rows(t, "confirmation_answer"); n != 1 || len(w.sink.refused) != 0 {
		t.Fatalf("%d answers and %d refusals, want 1 and 0", n, len(w.sink.refused))
	}
}

func TestAnAnswerToARequestWithNoValidSignatureIsRefusedRecordedAndStoresNothing(t *testing.T) {
	forged := map[string]func(*grants.ConfirmationRequestBody){
		"a changed packet hash": func(b *grants.ConfirmationRequestBody) {
			b.ApprovalPacketHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		},
		"a swapped request id": func(b *grants.ConfirmationRequestBody) { b.ConfirmationRequestID = "cfr_swapped01" },
		"another capability":   func(b *grants.ConfirmationRequestBody) { b.CapabilityID = "cap.other" },
		"another requirement":  func(b *grants.ConfirmationRequestBody) { b.ApproverRequirement = "SELF" },
		"another expiry":       func(b *grants.ConfirmationRequestBody) { b.ExpiresAt = "2099-01-01T00:00:00.000000Z" },
		"another principal":    func(b *grants.ConfirmationRequestBody) { b.PrincipalID = "prn_other" },
		"another requester":    func(b *grants.ConfirmationRequestBody) { b.RequesterID = "prn_other" },
		"another intent":       func(b *grants.ConfirmationRequestBody) { b.IntentID = "int_other" },
		"another tenant":       func(b *grants.ConfirmationRequestBody) { b.TenantID = "ten_bb" },
		"another binding hash": func(b *grants.ConfirmationRequestBody) {
			b.BindingHash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		},
	}
	for name, forge := range forged {
		t.Run(name, func(t *testing.T) {
			w := newSigWorld(t)
			n := w.newReq("sha256:l1", time.Hour, "")
			n.Forge = forge
			id := w.open(t, n)
			w.expectRefused(t, id, "prn_2")
		})
	}
	t.Run("no signature at all", func(t *testing.T) {
		w := newSigWorld(t)
		n := w.newReq("sha256:l1", time.Hour, "")
		n.Signer = nil // a row that was written before the migration, or by anything that is not Trust's writer
		id := w.open(t, n)
		w.expectRefused(t, id, "prn_2")
	})
	t.Run("a signature of a key Trust does not hold", func(t *testing.T) {
		w := newSigWorld(t)
		n := w.newReq("sha256:l1", time.Hour, "")
		n.Signer = granttest.New(t, "another trust")
		id := w.open(t, n)
		w.expectRefused(t, id, "prn_2")
	})
	t.Run("a store with no verifier", func(t *testing.T) {
		w := newSigWorld(t)
		id := w.open(t, w.newReq("sha256:l1", time.Hour, ""))
		w.a.Verifier = nil
		w.expectRefused(t, id, "prn_2")
	})
}

// expectRefused: the answer is refused with ErrRequestSignature, nothing is stored, and one CONFIRMATION_REFUSED of reason CONFIRMATION_BINDING_MISMATCH names the answering principal and the
// request; the same principal's second attempt records nothing more, another principal's records its own.
func (w *sigWorld) expectRefused(t *testing.T, id, approver string) {
	t.Helper()
	if err := w.answer(t, id, approver); !errors.Is(err, trustpg2.ErrRequestSignature) {
		t.Fatalf("an answer to a request with no valid signature: %v, want ErrRequestSignature", err)
	}
	if n := w.rows(t, "confirmation_answer") + len(w.sink.received); n != 0 {
		t.Fatalf("%d answers or CONFIRMATION_RECEIVED events were stored for a request that fails its signature", n)
	}
	if len(w.sink.refused) != 1 {
		t.Fatalf("%d refusals recorded, want 1", len(w.sink.refused))
	}
	r := w.sink.refused[0]
	if r.RequestID != id || r.PrincipalID != approver || r.PrincipalKind != "approver" || r.Reason != confirm.RefusalBindingMismatch || r.TenantID != "ten_aa" {
		t.Fatalf("the refusal recorded is %+v", r)
	}
	if err := w.answer(t, id, approver); !errors.Is(err, trustpg2.ErrRequestSignature) || len(w.sink.refused) != 1 {
		t.Fatalf("a second attempt by the same principal: %v with %d refusals, want ErrRequestSignature and still 1", err, len(w.sink.refused))
	}
	if err := w.answer(t, id, "prn_3"); !errors.Is(err, trustpg2.ErrRequestSignature) || len(w.sink.refused) != 2 {
		t.Fatalf("another principal: %v with %d refusals, want ErrRequestSignature and 2", err, len(w.sink.refused))
	}
}

// EC-E16: if the Record cannot take the refusal, the answer is still refused (an error, never a stored answer).
func TestARefusalThatTheRecordCannotTakeStillRefusesTheAnswer(t *testing.T) {
	w := newSigWorld(t)
	n := w.newReq("sha256:l1", time.Hour, "")
	n.Signer = nil
	id := w.open(t, n)
	w.sink.fail = true
	if err := w.answer(t, id, "prn_2"); err == nil {
		t.Fatal("an answer to an unsigned request was accepted while the Record was failing")
	}
	if n := w.rows(t, "confirmation_answer"); n != 0 {
		t.Fatalf("%d answers stored", n)
	}
}

// A2276: Latest, the read the grant path takes, says whether the signature verified, from the same check as the answer.
func TestLatestSaysWhetherTheRequestSignatureVerified(t *testing.T) {
	signed := newSigWorld(t)
	signed.open(t, signed.newReq("sha256:l1", time.Hour, ""))
	if got, ok, err := signed.a.Latest(reqCtx(t), "ten_aa", "prn_1", "int_1", 1); err != nil || !ok || !got.Signed {
		t.Fatalf("a signed request: %+v ok=%v err=%v, want Signed", got, ok, err)
	}
	unsigned := newSigWorld(t)
	n := unsigned.newReq("sha256:l1", time.Hour, "")
	n.Signer = nil
	unsigned.open(t, n)
	if got, ok, err := unsigned.a.Latest(reqCtx(t), "ten_aa", "prn_1", "int_1", 1); err != nil || !ok || got.Signed {
		t.Fatalf("an unsigned request: %+v ok=%v err=%v, want not Signed", got, ok, err)
	}
	forged := newSigWorld(t)
	n = forged.newReq("sha256:l1", time.Hour, "")
	n.Forge = func(b *grants.ConfirmationRequestBody) { b.CapabilityID = "cap.other" }
	forged.open(t, n)
	if got, ok, err := forged.a.Latest(reqCtx(t), "ten_aa", "prn_1", "int_1", 1); err != nil || !ok || got.Signed {
		t.Fatalf("a request signed over another body: %+v ok=%v err=%v, want not Signed", got, ok, err)
	}
	noVerifier := newSigWorld(t)
	noVerifier.open(t, noVerifier.newReq("sha256:l1", time.Hour, ""))
	noVerifier.a.Verifier = nil
	if got, ok, err := noVerifier.a.Latest(reqCtx(t), "ten_aa", "prn_1", "int_1", 1); err != nil || !ok || got.Signed {
		t.Fatalf("a store with no verifier: %+v ok=%v err=%v, want not Signed", got, ok, err)
	}
}
