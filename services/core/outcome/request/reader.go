package request

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// reader.go: the Record reader PORT and GrantRequests, which implements the write path's Requests over Build (LANE-5 slice 4; A675, A692; interim; REQ-VER-001, REQ-OUT-001;
// INV-04, INV-12, AGENT-13). Nothing here opens a database: Reader is implemented in outcome/store on the outcome login, and Outcomes by the composition from the pack.

// ErrNotFound is returned by a Reader for a grant that has no receipt, grant or decision of the tenant. A row of another tenant is never found (INV-12).
var ErrNotFound = errors.New("request: no receipt for the grant")

// Facts are what Execution wrote for one grant, as the reader finds them: the receipt row with its signed document, the grant's capability, plan hash and intent hash, the decision's
// intent and intent hash, and the receipt's step_params as canonical text (A692: only the params the outcome definition's PLAN_PARAM bindings name).
type Facts struct {
	Receipt            verifier.Receipt
	CapabilityID       string // the grant's capability: it names the plan step and picks the outcome definition
	IntentID           string // the Decision Record's intent
	DecisionIntentHash string // the Decision Record's intent hash
	GrantIntentHash    string // the grant's intent hash
	PlanHash           string // the grant's plan hash
	StepParams         map[string]string
	// Epoch is the logical-resolution epoch stored with the admitted intent the grant's decision was made on (A798: the stored epoch, not a live read, so the verification replays
	// deterministically, INV-21). 0 means the intent has no stored row for the reader: an EPOCH binding is then refused (INV-19).
	Epoch   int
	Subject string // the intent's resolved subject reference `<vertical>.<kind>:<id>` (A783); empty when the reader could not read one
}

// Reader reads the Facts of a grant as the tenant. An absent row is ErrNotFound.
type Reader interface {
	Load(ctx context.Context, tenantID, grantID string) (Facts, error)
}

// Signatures is the caller's check of the receipt signature (outcome/receiptsig.Checker).
type Signatures interface {
	Check(ctx context.Context, r verifier.Receipt) (verifier.Authenticity, error)
}

// StoredReceiptAlarm raises the alarm for a stored receipt whose signature check said INVALID (A1790(a)): ONE SECURITY_EVENT SIGNATURE_INVALID for the receipt, once per receipt however often it
// is refused. Without it a receipt tampered with after it was written is refused here, before the verifier sees it, and the Record never learns of it (REQ-SEC-005, AGENT-21). The receipt is
// handed over as stored. An error means the alarm was not written; the refusal stands either way.
type StoredReceiptAlarm interface {
	RaiseStoredReceiptInvalid(ctx context.Context, r verifier.Receipt) error
}

// CauseStoredReceiptFailedReverification is the cause the SECURITY_EVENT SIGNATURE_INVALID of a stored receipt carries: fixed text, naming no identifier, key or signature (AGENT-13).
const CauseStoredReceiptFailedReverification = "stored receipt failed re-verification"

// Outcome is what the pack gives for one capability: the outcome definition, the predicate variable that names the subject, where each variable's value is read, and the retry safety.
type Outcome struct {
	Definition      Definition
	SubjectVariable string
	Bindings        map[string]Source
	Capability      Capability
}

// Outcomes gives the pack's Outcome for a capability of a tenant.
type Outcomes interface {
	For(ctx context.Context, tenantID, capabilityID string) (Outcome, error)
}

// IDs makes the id of one verification.
type IDs interface {
	ID(prefix string) (string, error)
}

// GrantRequests builds the verification request of a grant. It implements the Requests of orchestrator/portadapters/verifier.
type GrantRequests struct {
	Reader     Reader
	Signatures Signatures
	Outcomes   Outcomes
	IDs        IDs
	// Alarm is required: a source with none would refuse a forged stored receipt in silence (A1790(a)).
	Alarm StoredReceiptAlarm
}

// For reads the facts of the grant and builds the request, or refuses. The reader is a port that may be wrong, so what it returns is checked against the call: the tenant and the grant
// are the caller's, the pack is asked for the GRANT's capability, and the receipt must have run that capability. The decision and the grant must share one intent hash. The signature is
// checked on the receipt as stored, before the receipt's own columns are compared with the grant's capability and intent hash (a column changed after signing is a forgery, not a
// mismatch), and only VALID passes (Build). A receipt whose check says INVALID is also reported to the Alarm (A1790(a)): the refusal below stands whatever the Alarm answers, and
// an Alarm that fails is returned beside it, never swallowed. A fresh verification id is made for each call (it is the id of the verdict that follows, INV-04).
func (s GrantRequests) For(ctx context.Context, tenantID, grantID string) (verifier.Request, error) {
	if s.Reader == nil || s.Signatures == nil || s.Outcomes == nil || s.IDs == nil || s.Alarm == nil || !clean(tenantID) || !clean(grantID) {
		return verifier.Request{}, ErrIncomplete
	}
	f, err := s.Reader.Load(ctx, tenantID, grantID)
	if err != nil {
		return verifier.Request{}, fmt.Errorf("request: read the grant: %w", err)
	}
	// A receipt of another tenant or grant is not this tenant's evidence: it is refused before anything is checked and raises nothing, because the alarm writes under the caller's tenant
	// and must never name another tenant's receipt (INV-12). Every other fact is compared only after the signature check, which covers the receipt's own columns (logical_action among
	// them): a stored column changed after the receipt was signed is a forgery the check sees, and it must not be left silent behind a mismatch (A1790(a)).
	if f.Receipt.TenantID != tenantID || f.Receipt.GrantID != grantID {
		return verifier.Request{}, ErrMismatch
	}
	auth, err := s.Signatures.Check(ctx, f.Receipt)
	if err != nil {
		return verifier.Request{}, fmt.Errorf("request: check the receipt signature: %w", err)
	}
	if auth != verifier.AuthInvalid {
		if f.Receipt.LogicalAction != f.CapabilityID || f.GrantIntentHash != f.DecisionIntentHash {
			return verifier.Request{}, ErrMismatch
		}
		return s.build(ctx, tenantID, f, auth)
	}
	// INVALID: the receipt is refused below whatever else is true of it (Build takes only VALID), so the alarm does not wait for the rest of the build and no failure of the rest hides it.
	if _, err = s.build(ctx, tenantID, f, auth); err == nil {
		err = ErrReceiptNotVerified // unreachable while Build refuses a receipt not found VALID; kept so an INVALID receipt can never come back with a request
	}
	if aerr := s.Alarm.RaiseStoredReceiptInvalid(ctx, f.Receipt); aerr != nil {
		err = errors.Join(err, fmt.Errorf("request: raise SECURITY_EVENT SIGNATURE_INVALID: %w", aerr))
	}
	return verifier.Request{}, err
}

// build reads the pack's outcome, makes the verification id and builds the request. It never writes.
func (s GrantRequests) build(ctx context.Context, tenantID string, f Facts, auth verifier.Authenticity) (verifier.Request, error) {
	out, err := s.Outcomes.For(ctx, tenantID, f.CapabilityID)
	if err != nil {
		return verifier.Request{}, fmt.Errorf("request: the pack's outcome: %w", err)
	}
	id, err := s.IDs.ID("vrf")
	if err != nil {
		return verifier.Request{}, fmt.Errorf("request: make the verification id: %w", err)
	}
	r := f.Receipt
	in := Inputs{
		VerificationID: id,
		Receipt: Receipt{ReceiptID: r.ReceiptID, TenantID: r.TenantID, GrantID: r.GrantID, PrincipalID: r.PrincipalID, IdempotencyKey: r.IdempotencyKey, State: r.State,
			RawStatus: r.RawStatus, ExternalAck: r.ExternalAck, Document: r.Document, SigKeyID: r.SigKeyID, SigValue: r.SigValue},
		Authenticity: auth,
		Plan: Plan{TenantID: tenantID, IntentID: f.IntentID, IntentHash: f.GrantIntentHash, PlanHash: f.PlanHash,
			Steps: []Step{{CapabilityID: f.CapabilityID, Params: f.StepParams}}},
		Expect:           Expect{TenantID: tenantID, IntentID: f.IntentID, IntentHash: f.DecisionIntentHash, PlanHash: f.PlanHash},
		StepCapabilityID: f.CapabilityID,
		Capability:       out.Capability,
		Outcome:          out.Definition,
		SubjectVariable:  out.SubjectVariable,
		Bindings:         out.Bindings,
		Subject:          f.Subject,
	}
	if NeedsEpoch(out.Bindings) && f.Epoch >= 1 {
		// A798: the epoch stored with the decision's intent, never a live read of the case list (INV-21); a missing one is not bound and Build refuses it (INV-19).
		epoch := f.Epoch
		in.Epoch = &epoch
	}
	return Build(in)
}
