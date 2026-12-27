package proposalgateway

// BEN-39 P6: the admission of a recorded proposal (A1490 D5, D6; REQ-TRU-011, REQ-INT-001; INV-01, INV-02, AGENT-09). The deterministic builder turns the
// proposal into an intent-object.v5 (no model), the gate admits it on the same checks as every intent, and the intent store records INTENT_ADMITTED and keeps
// it. A builder refusal or a gate rejection is recorded as INTENT_REJECTED_AT_GATE with its codes only, then answered as a refusal; nothing is repaired.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// Builder is the deterministic proposal-to-intent builder (understanding/proposal).
type Builder interface {
	Build(p contracts.ActionProposalV1, s understanding.AgentSession, r proposal.Ref) ([]byte, error)
}

// ProposalGate is the gate's proposal rule (understanding.Gate.AdmitProposal).
type ProposalGate interface {
	AdmitProposal(raw []byte, a understanding.AgentSession, correlationID string, enabled bool) (understanding.ProposalIntent, error)
}

// IntentSaver is the tenant's intent store (intentstore.Store): INTENT_ADMITTED first, then the row, in one transaction.
type IntentSaver interface {
	Save(ctx context.Context, actor string, a intentstore.Admitted) (intentstore.Ref, error)
}

// Rejections records INTENT_REJECTED_AT_GATE (interpreter.RecordRecorder.Rejected): the codes, never the proposal's text.
type Rejections interface {
	Rejected(ctx context.Context, s interpreter.Subject, reasons []understanding.Reason) error
}

// Subjects names the resolved subject of an admitted intent (the pack's subject slot, filled from the proposal's target) and answers its logical
// resolution epoch in the session's tenant and principal (A520, DEBT-54 part 2), as the Mode 1 Interpreter's Subject and Epochs do. An intent with no
// subject has the creation epoch. Required: an epoch is never assumed for a subject (a wrong epoch is a wrong idempotency key).
type Subjects interface {
	SubjectOf(obj contracts.IntentObjectV5) (string, bool)
	EpochOf(ctx context.Context, tenantID, principalID, subjectRef string) (int, error)
}

// TenantStores gives the stores of one tenant, never another's (INV-12).
type TenantStores interface {
	For(tenantID string) (IntentSaver, Rejections, error)
}

// Admission is the Admitter of the gateway. Enabled is the same deployment setting the gateway reads (A1499).
type Admission struct {
	Enabled  bool
	Build    Builder
	Gate     ProposalGate
	Stores   TenantStores
	Subjects Subjects
}

// Admit builds, gates and stores the intent of one recorded proposal and returns its reference ("<intent_id>@1"). A refusal is a *Refusal after its
// INTENT_REJECTED_AT_GATE is in the Record; if that append fails, the answer is UNDETERMINED, never a refusal the Record does not hold.
func (m Admission) Admit(ctx context.Context, p contracts.ActionProposalV1, s understanding.AgentSession, ref proposal.Ref) (string, error) {
	if m.Build == nil || m.Gate == nil || m.Stores == nil || m.Subjects == nil {
		return "", errors.New("proposalgateway: the admission is not wired")
	}
	saver, rejections, err := m.Stores.For(s.TenantID)
	if err != nil {
		return "", err
	}
	subject := interpreter.Subject{TenantID: s.TenantID, Actor: actorOf(s), CorrelationID: ref.CorrelationID}
	raw, err := m.Build.Build(p, s, ref)
	var built *proposal.Error
	if errors.As(err, &built) {
		if built.Reason == proposal.ReasonSession {
			return "", err // an incomplete session or reference is the caller's bug, not the agent's proposal: not a rejection to record
		}
		return "", refusedAfter(ctx, rejections, subject, []understanding.Reason{understanding.Reason(built.Reason)}, refusedRequest("INTENT_INVALID"))
	}
	if err != nil {
		return "", err
	}
	admitted, err := m.Gate.AdmitProposal(raw, s, ref.CorrelationID, m.Enabled)
	var rejected *understanding.Rejection
	if errors.As(err, &rejected) {
		if slices.Contains(rejected.Reasons, understanding.ReasonIdentityNotInOrder) {
			return "", err // as the Mode 1 Interpreter: the session the caller passed is incomplete, not a rejection to record
		}
		codes := make([]string, len(rejected.Reasons))
		for i, r := range rejected.Reasons {
			codes[i] = string(r)
		}
		return "", refusedAfter(ctx, rejections, subject, rejected.Reasons, gateRefusal(codes))
	}
	if err != nil {
		return "", err
	}
	obj := admitted.Object()
	a := intentstore.Admitted{TenantID: s.TenantID, IntentID: string(obj.IntentId), Version: 1, IntentNode: string(obj.IntentNode), IntentHash: admitted.Hash(),
		CorrelationID: ref.CorrelationID, JSON: admitted.JSON(), LogicalResolutionEpoch: intentstore.CreationEpoch}
	if subject, ok := m.Subjects.SubjectOf(obj); ok {
		epoch, err := m.Subjects.EpochOf(ctx, s.TenantID, s.PrincipalID, subject)
		if err != nil {
			return "", err
		}
		if epoch < 1 {
			return "", errors.New("proposalgateway: the subject's epoch is not positive")
		}
		a.SubjectRef, a.LogicalResolutionEpoch = subject, epoch
	}
	if _, err := saver.Save(ctx, subject.Actor, a); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s@1", a.IntentID), nil
}

// refusedAfter records the rejection, then refuses with code. A Record that cannot take it makes the answer UNDETERMINED (EC-E16).
func refusedAfter(ctx context.Context, r Rejections, s interpreter.Subject, reasons []understanding.Reason, refusal *Refusal) error {
	if err := r.Rejected(ctx, s, reasons); err != nil {
		diagnoseRecordFailure("rejected", err)
		return undetermined("RECORD_INTEGRITY_FAILURE")
	}
	return refusal
}

// actorOf is the actor of the proposal's intent and of its gate refusal, both written as Mode 1 writes them: the principal's kind in its stored (v1..v4) name, A1072
// (chain.StoredKind, as cmd/core's gateway identity does). INTENT_REJECTED_AT_GATE is a record-event.v3 type, and the chain refuses a v6 kind name in a v3 event.
func actorOf(s understanding.AgentSession) string {
	return fmt.Sprintf("%s:%s", chain.StoredKind(s.PrincipalType), s.PrincipalID)
}

// Reject records the gate's refusal of a body outside the contract whose signature verified (A1518, A1679): INTENT_REJECTED_AT_GATE with the reasons, on the
// request's correlation, in the session's tenant.
func (m Admission) Reject(ctx context.Context, s understanding.AgentSession, correlationID string, reasons []understanding.Reason) error {
	if m.Stores == nil {
		return errors.New("proposalgateway: the admission is not wired")
	}
	_, rejections, err := m.Stores.For(s.TenantID)
	if err != nil {
		return err
	}
	return rejections.Rejected(ctx, interpreter.Subject{TenantID: s.TenantID, Actor: actorOf(s), CorrelationID: correlationID}, reasons)
}
