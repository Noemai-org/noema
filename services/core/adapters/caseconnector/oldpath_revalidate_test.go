package caseconnector_test

// THE OLD PATH, FROZEN (EXE-16; A1860, A1893). This is execution/bridge/revalidate.go as it was at e00916268 (release A), with the package name changed and nothing else: the reference the parity proof compares
// the generic path with, so that the proof outlives the retirement of the old path. It is a test file: no process can run it. It is never edited; a rule that changes is a listed difference.

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// Facts a failed revalidation names (the descriptors' revalidation_reads, PERD REQ-EXE-003).
const (
	FactCaseStatus  = "case_status"
	FactCaseVersion = "case_version"
	FactOpenCases   = "open_cases"

	// FactExistingComplaint: a complaint reference is already logged for the case (the descriptor's `existing_complaint_reference`).
	FactExistingComplaint = "existing_complaint_reference"
)

// CaseRevalidator is E7 for mock-case: it re-reads exactly what the descriptors of the two capabilities name,
// fresh, and compares it with what the grant was issued against. Any read that cannot be made is an error, which
// the controller turns into a void grant (REVALIDATION_UNAVAILABLE); an unreadable answer is never a pass.
//
// Not read here: `subject_resource.status` of create_escalation_case. It is a read of the bank ledger, which is
// Tushe-dependent work the Founder paused on 25 Oct 2026; the revalidation of that fact is added with the ledger
// adapter.
//
// Finished is the finished statuses of the case system for a capability, by the pack that declares it. Every other status counts as open (A2036), so a word the pack does not know stops a create
// and is never "no open case". With none given, the one word in use before packs could declare theirs applies.
//
// Records is read for the complaint capability only. With none, a complaint cannot be revalidated and the controller voids the grant.
type CaseRevalidator struct {
	Case     adapters.Case
	Records  adapters.CaseRecords
	Finished func(capabilityID string) packdoc.FinishedStatuses
}

var _ controller.Revalidator = CaseRevalidator{}

// WithFinished is the revalidator with the packs' finished statuses.
func (r CaseRevalidator) WithFinished(f func(capabilityID string) packdoc.FinishedStatuses) CaseRevalidator {
	r.Finished = f
	return r
}

func (r CaseRevalidator) finished(capabilityID string) packdoc.FinishedStatuses {
	if r.Finished == nil {
		return packdoc.FinishedStatuses{}
	}
	return r.Finished(capabilityID)
}

// takesFollowUp is whether a case in this status can take a follow-up write: it has a status, and not a finished one.
func (r CaseRevalidator) takesFollowUp(capabilityID, status string) bool {
	return status != "" && !r.finished(capabilityID).Has(status)
}

// Revalidate implements controller.Revalidator.
func (r CaseRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	switch step.CapabilityID {
	case CapRouteToInternalOwner:
		return r.route(ctx, g, step)
	case CapCreateEscalationCase:
		return r.create(ctx, g, step)
	case CapRecordInvestigationEvidence:
		return r.caseStatus(ctx, g, step)
	case CapLogComplaintReference:
		return r.complaint(ctx, g, step)
	}
	return controller.Revalidation{}, fmt.Errorf("bridge: no revalidation for capability %q", step.CapabilityID)
}

// caseOf reads the case a follow-up write acts on: the plan's case_id, which the grant binds through the plan hash and the params hash (A1315). The grant's target is the transaction, never
// a case. The case must be the grant's tenant's and principal's own and must be a case of the grant's transaction, by the whole reference (A1313); anything else, or a case that cannot be read,
// is an error and the grant is void (INV-03, INV-12).
func (r CaseRevalidator) caseOf(ctx context.Context, g controller.Grant, step controller.PlanStep) (adapters.CaseRecord, error) {
	id, ok := strParam(step.Params, paramCaseID)
	if !ok {
		return adapters.CaseRecord{}, errors.New("bridge: the plan step names no case")
	}
	c, err := r.Case.GetCase(ctx, g.TenantID, id)
	if err != nil {
		return adapters.CaseRecord{}, err
	}
	if c.CaseID != id || c.TenantID != g.TenantID || c.PrincipalID != g.PrincipalID || c.TransactionRef != g.TargetRef {
		return adapters.CaseRecord{}, errors.New("bridge: the case is not a case of this grant's tenant, principal and transaction")
	}
	return c, nil
}

// route: the case still exists, is not finished and is the grant's own. Its current version token is the version the write is conditional on (A1315): the sealed snapshot did not read the case.
func (r CaseRevalidator) route(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	c, err := r.caseOf(ctx, g, step)
	if err != nil {
		return controller.Revalidation{}, err
	}
	if !r.takesFollowUp(step.CapabilityID, c.Status) {
		return controller.Revalidation{Passed: false, ChangedFacts: []string{FactCaseStatus}}, nil
	}
	return controller.Revalidation{Passed: true, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "case:" + c.CaseID, Source: "mock-case", VersionToken: c.VersionToken}}}, nil
}

// create: no case that is not finished exists for this principal and transaction in this resolution epoch (the
// case-dedupe rule of the graph's precondition). A case an earlier attempt of the same action may have created
// therefore fails the revalidation: the answer to an unknown outcome is to verify by key, not to write again.
// An incomplete page proves nothing, so it is an error and not a pass.
func (r CaseRevalidator) create(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	txRef, ok := strParam(step.Params, paramTransactionRef)
	if !ok {
		return controller.Revalidation{}, errors.New("bridge: the plan step has no transaction_ref")
	}
	epoch, ok := epochParam(step.Params[paramEpoch])
	if !ok {
		return controller.Revalidation{}, errors.New("bridge: the plan step has no readable epoch")
	}
	page, err := r.Case.FindCases(ctx, adapters.CaseQuery{TenantID: g.TenantID, PrincipalID: g.PrincipalID, TransactionRef: txRef})
	if err != nil {
		return controller.Revalidation{}, err
	}
	if !wholeList(page.Complete, page.NextCursor) {
		return controller.Revalidation{}, errors.New("bridge: the case list is incomplete, so absence cannot be concluded")
	}
	finished := r.finished(step.CapabilityID)
	for _, c := range page.Items {
		if !finished.Has(c.Status) && c.Epoch == epoch {
			return controller.Revalidation{Passed: false, ChangedFacts: []string{FactOpenCases}}, nil
		}
	}
	return controller.Revalidation{Passed: true}, nil
}

// caseStatus is the one read of the evidence capability: the case is the grant's own, still exists and is not finished. A case that cannot be read is an error.
func (r CaseRevalidator) caseStatus(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	_, rev, err := r.openCase(ctx, g, step)
	return rev, err
}

// openCase is the case of the plan's case_id and whether it can take a follow-up.
func (r CaseRevalidator) openCase(ctx context.Context, g controller.Grant, step controller.PlanStep) (adapters.CaseRecord, controller.Revalidation, error) {
	c, err := r.caseOf(ctx, g, step)
	if err != nil {
		return adapters.CaseRecord{}, controller.Revalidation{}, err
	}
	if !r.takesFollowUp(step.CapabilityID, c.Status) {
		return c, controller.Revalidation{Passed: false, ChangedFacts: []string{FactCaseStatus}}, nil
	}
	return c, controller.Revalidation{Passed: true}, nil
}

// complaint: the case is not finished and holds no complaint. This is the first line against a second complaint, not the guard: a rival can write between this read
// and the write, and the target's conditional create (If-None-Match: *) refuses it atomically (A185). An incomplete page proves nothing and is an error, not a pass.
func (r CaseRevalidator) complaint(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if r.Records == nil {
		return controller.Revalidation{}, errors.New("bridge: no records adapter, so the complaints of the case cannot be read")
	}
	c, base, err := r.openCase(ctx, g, step)
	if err != nil {
		return controller.Revalidation{}, err
	}
	page, err := r.Records.FindComplaints(ctx, adapters.RecordQuery{TenantID: g.TenantID, CaseID: c.CaseID})
	if err != nil {
		return controller.Revalidation{}, err
	}
	if !wholeList(page.Complete, page.NextCursor) {
		return controller.Revalidation{}, errors.New("bridge: the complaint list is incomplete, so absence cannot be concluded")
	}
	changed := base.ChangedFacts
	if len(page.Items) > 0 {
		changed = append(changed, FactExistingComplaint)
	}
	return controller.Revalidation{Passed: len(changed) == 0, ChangedFacts: changed}, nil
}
