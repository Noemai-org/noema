package grants_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

// approvalFacts is SYNTHETIC evidence of one approval.
func approvalFacts() grants.ApprovalEvidence {
	return grants.ApprovalEvidence{TenantID: "ten_aa", CorrelationID: "corr_Ap1", Actor: "approver:prn_2", ConfirmationRequestID: "cfr_Ap1", ConfirmationID: "cfe_Ap1", Accepted: true,
		Method: []string{"hwk", "user"}, AuthenticatedAt: "2026-12-24T09:00:00Z", Channel: "synthetic_channel", BindingHash: "sha256:aa"}
}

// TRU-15 (REQ-TRU-009, INV-12, INV-25): the signature covers every fact and every member that says whose answer to which request it is, so none can change and it cannot be moved.
func TestApprovalEvidenceVerifiesOnlyAsItWasSigned(t *testing.T) {
	k := granttest.New(t, "approval")
	sig, err := grants.SignApprovalEvidence(context.Background(), k, approvalFacts())
	if err != nil || k.V.VerifyApprovalEvidence(approvalFacts(), sig) != nil {
		t.Fatalf("the signer's own evidence: %v, %v", err, k.V.VerifyApprovalEvidence(approvalFacts(), sig))
	}
	for name, change := range map[string]func(*grants.ApprovalEvidence){
		"tenant":        func(e *grants.ApprovalEvidence) { e.TenantID = "ten_bb" },
		"correlation":   func(e *grants.ApprovalEvidence) { e.CorrelationID = "corr_Ap2" },
		"actor":         func(e *grants.ApprovalEvidence) { e.Actor = "approver:prn_3" },
		"request":       func(e *grants.ApprovalEvidence) { e.ConfirmationRequestID = "cfr_Ap2" },
		"confirmation":  func(e *grants.ApprovalEvidence) { e.ConfirmationID = "cfe_Ap2" },
		"answer":        func(e *grants.ApprovalEvidence) { e.Accepted = false },
		"method":        func(e *grants.ApprovalEvidence) { e.Method = []string{"hwk"} },
		"authenticated": func(e *grants.ApprovalEvidence) { e.AuthenticatedAt = "2026-12-24T09:00:01Z" },
		"channel":       func(e *grants.ApprovalEvidence) { e.Channel = "other_channel" },
		"binding":       func(e *grants.ApprovalEvidence) { e.BindingHash = "sha256:bb" },
	} {
		e := approvalFacts()
		change(&e)
		if err := k.V.VerifyApprovalEvidence(e, sig); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a changed %s: got %v, want ErrSignature", name, err)
		}
	}
	if err := k.V.VerifyApprovalEvidence(approvalFacts(), contracts.CommonV1Sig{KeyId: granttest.OlderID, Value: sig.Value}); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("the signature under another key id: got %v, want ErrSignature", err)
	}
	if err := granttest.New(t, "forger").V.VerifyApprovalEvidence(approvalFacts(), sig); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("another ring's keys: got %v, want ErrSignature", err)
	}
}

func TestOnlyTrustsSignerSignsApprovalEvidence(t *testing.T) {
	for name, s := range map[string]grants.Signer{"no signer": nil, "a Record emitter's key": sigtest.Synthetic("approval", "core-trust.ed25519.1")} {
		if sig, err := grants.SignApprovalEvidence(context.Background(), s, approvalFacts()); err == nil || sig != (contracts.CommonV1Sig{}) {
			t.Errorf("%s: got %+v, %v; want no signature", name, sig, err)
		}
	}
}

// The signed bytes are those the contract states (record-event.v4 ConfirmationApproval), written out here by hand: the label, a zero byte and the JCS form of exactly these members, the key id with them.
func TestTheSignedBytesOfApprovalEvidenceAreTheContracts(t *testing.T) {
	k := granttest.New(t, "approval")
	sig, err := grants.SignApprovalEvidence(context.Background(), k, approvalFacts())
	if err != nil {
		t.Fatal(err)
	}
	want := "noema/confirmation-approval/v1\x00" + `{"accepted":true,"actor":"approver:prn_2","authenticated_at":"2026-12-24T09:00:00Z","binding_hash":"sha256:aa","channel":"synthetic_channel","confirmation_id":"cfe_Ap1",` +
		`"confirmation_request_id":"cfr_Ap1","correlation_id":"corr_Ap1","key_id":"trust.ed25519.2","method":["hwk","user"],"tenant_id":"ten_aa"}`
	raw, err := hex.DecodeString(sig.Value)
	if err != nil || !ed25519.Verify(k.Public(granttest.NewestID), []byte(want), raw) {
		t.Errorf("the signature is not over the contract's bytes (%v)", err)
	}
}
