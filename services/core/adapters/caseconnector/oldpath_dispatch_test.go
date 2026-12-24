package caseconnector_test

// THE OLD PATH, FROZEN (EXE-16; A1860, A1893). This is execution/bridge/dispatch.go as it was at 306c24d39 (release A), with the package name changed and nothing else: the reference the parity proof compares
// the generic path with, so that the proof outlives the retirement of the old path. It is a test file: no process can run it. It is never edited; a rule that changes is a listed difference.

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/predicate"
)

// Capability IDs of the fintech pack that act on mock-case (packs/fintech_v1.json). They are data in the pack; they
// are named here only because this bridge is the adapter side of exactly these two descriptors.
const (
	CapCreateEscalationCase = "fin.cap.create_escalation_case"
	CapRouteToInternalOwner = "fin.cap.route_to_internal_owner"

	// The two append-only capabilities of EXE-05 slice 2 (ruling A157): evidence and a complaint reference on a case. The complaint is dispatched only as a create
	// conditional on the case having no complaint (If-None-Match: *), because it is CONDITIONAL_WRITE and irreversible and E7 alone cannot close the race between two
	// executions: the target's atomic create is the guard (ruling A185, noema#537; EXE-09). The Security Reviewer's P1 on noema#491 removed it until then.
	CapRecordInvestigationEvidence = "fin.cap.record_investigation_evidence"
	CapLogComplaintReference       = "fin.cap.log_complaint_reference"
)

// Parameter names of the capabilities (the `input_schema` of their descriptors).
const (
	paramTransactionRef  = "transaction_ref"
	paramReasonCode      = "reason_code"
	paramCreatedByIntent = "created_by_intent"
	paramEpoch           = "epoch"
	paramOwnerQueue      = "owner_queue"
	paramPriority        = "priority"
	paramCaseID          = "case_id"
	paramPayload         = "payload"
)

// CaseDispatcher is the Dispatcher of E9 for mock-case. It makes exactly one adapter call per Dispatch and never
// retries (REQ-EXE-006): the answer is reported as a transport class and Execution classifies it (REQ-EXE-007).
// A capability it has no mapping for, a parameter it does not know, and a conditional write sent without an
// expected version are adapter defects, never calls: there is no callable path for them (REQ-CAP-002, REQ-EXE-004).
//
// Records is the evidence and complaint half of mock-case. With none, the two append-only capabilities have no mapping and Dispatch makes no call.
type CaseDispatcher struct {
	Case    adapters.Case
	Records adapters.CaseRecords
}

var _ controller.Dispatcher = CaseDispatcher{}

func defect(raw string) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: raw}
}

// Dispatch implements controller.Dispatcher.
func (d CaseDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	timeout := time.Duration(req.TimeoutMS) * time.Millisecond
	switch req.CapabilityID {
	case CapCreateEscalationCase:
		in, raw := createInput(req, timeout)
		if raw != "" {
			return defect(raw)
		}
		return fromWrite(d.Case.CreateCase(ctx, in))
	case CapRouteToInternalOwner:
		in, raw := routeInput(req, timeout)
		if raw != "" {
			return defect(raw)
		}
		return fromWrite(d.Case.RouteCase(ctx, in))
	case CapRecordInvestigationEvidence:
		if d.Records == nil {
			return defect("NO_ADAPTER_FOR_CAPABILITY")
		}
		in, raw := evidenceInput(req, timeout)
		if raw != "" {
			return defect(raw)
		}
		return fromWrite(d.Records.AppendEvidence(ctx, in))
	case CapLogComplaintReference:
		if d.Records == nil {
			return defect("NO_ADAPTER_FOR_CAPABILITY")
		}
		in, raw := complaintInput(req, timeout)
		if raw != "" {
			return defect(raw)
		}
		return fromWrite(d.Records.LogComplaint(ctx, in))
	}
	return defect("NO_ADAPTER_FOR_CAPABILITY")
}

func fromWrite(w adapters.WriteResult) controller.TransportResult {
	return controller.TransportResult{Class: controller.TransportClass(w.Class), ExternalAck: w.ExternalAck, RawCode: w.RawCode, KeyCollision: w.KeyCollision}
}

func strParam(p map[string]any, name string) (string, bool) {
	v, ok := p[name].(string)
	return v, ok && v != ""
}

// unknownParam returns the first parameter name that is not in allowed ("" when there is none).
func unknownParam(p map[string]any, allowed ...string) string {
	for k := range p {
		known := false
		for _, a := range allowed {
			if k == a {
				known = true
			}
		}
		if !known {
			return k
		}
	}
	return ""
}

// maxEpoch is the largest integer every plan and every contract in the system carries exactly, the predicate language's own bound.
const maxEpoch = predicate.MaxInteger

// epochPattern is the canonical decimal form of the epoch: bare digits, no leading zero, no sign, no space.
var epochPattern = regexp.MustCompile(`\A(0|[1-9][0-9]*)\z`)

// epochParam reads the epoch of a create: an int64, or the canonical decimal string of one that the plan carries it as (a plan's fact is text, A1303). A sign, a leading zero, a space, a float, an
// empty string and a value over maxEpoch are refused, and so is any other type.
func epochParam(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case string:
		if !epochPattern.MatchString(x) {
			return 0, false
		}
		n, err := strconv.Atoi(x)
		return int64(n), err == nil && int64(n) <= maxEpoch
	}
	return 0, false
}

func createInput(req controller.DispatchRequest, timeout time.Duration) (adapters.CreateCaseInput, string) {
	p := req.Params
	if k := unknownParam(p, paramTransactionRef, paramReasonCode, paramCreatedByIntent, paramEpoch, paramOwnerQueue, paramPriority); k != "" {
		return adapters.CreateCaseInput{}, "UNKNOWN_PARAMETER"
	}
	txRef, ok1 := strParam(p, paramTransactionRef)
	reason, ok2 := strParam(p, paramReasonCode)
	intent, ok3 := strParam(p, paramCreatedByIntent)
	epoch, ok4 := epochParam(p[paramEpoch])
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return adapters.CreateCaseInput{}, "MISSING_PARAMETER"
	}
	queue, _ := p[paramOwnerQueue].(string)
	priority, _ := p[paramPriority].(string)
	return adapters.CreateCaseInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, PrincipalID: req.PrincipalID, TransactionRef: txRef,
		ReasonCode: reason, CreatedByIntent: intent, Epoch: epoch, OwnerQueue: queue, Priority: priority, Timeout: timeout}, ""
}

func routeInput(req controller.DispatchRequest, timeout time.Duration) (adapters.RouteCaseInput, string) {
	p := req.Params
	if k := unknownParam(p, paramCaseID, paramReasonCode, paramOwnerQueue); k != "" { // the reason code builds the write's key only (A1314) and is not sent
		return adapters.RouteCaseInput{}, "UNKNOWN_PARAMETER"
	}
	caseID, raw := targetCase(req)
	if raw != "" {
		return adapters.RouteCaseInput{}, raw
	}
	queue, ok := strParam(p, paramOwnerQueue)
	if !ok {
		return adapters.RouteCaseInput{}, "MISSING_PARAMETER"
	}
	if len(req.ExpectedFrom) != 1 || req.ExpectedFrom[0].VersionToken == "" {
		return adapters.RouteCaseInput{}, "CONDITIONAL_WRITE_WITHOUT_EXPECTED_VERSION"
	}
	return adapters.RouteCaseInput{TenantID: req.TenantID, CaseID: caseID, OwnerQueue: queue, ExpectedVersionToken: req.ExpectedFrom[0].VersionToken, IdempotencyKey: req.IdempotencyKey, Timeout: timeout}, ""
}

// targetCase returns the case a follow-up write acts on: the plan's case_id (A1315). The grant's target is the transaction and never a case; the case is bound to the grant by the plan hash and
// the params hash, and that it is the grant's tenant's, principal's and transaction's own is checked at revalidation. The second result is the defect code, "" when there is none.
func targetCase(req controller.DispatchRequest) (string, string) {
	caseID, ok := strParam(req.Params, paramCaseID)
	if !ok {
		return "", "MISSING_PARAMETER"
	}
	return caseID, ""
}

func evidenceInput(req controller.DispatchRequest, timeout time.Duration) (adapters.AppendEvidenceInput, string) {
	if k := unknownParam(req.Params, paramCaseID, paramPayload, paramReasonCode); k != "" { // the reason code builds the write's key only (A1314) and is not sent
		return adapters.AppendEvidenceInput{}, "UNKNOWN_PARAMETER"
	}
	caseID, raw := targetCase(req)
	if raw != "" {
		return adapters.AppendEvidenceInput{}, raw
	}
	payload, ok := strParam(req.Params, paramPayload)
	if !ok {
		return adapters.AppendEvidenceInput{}, "MISSING_PARAMETER"
	}
	return adapters.AppendEvidenceInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, CaseID: caseID, Payload: payload, Timeout: timeout}, ""
}

func complaintInput(req controller.DispatchRequest, timeout time.Duration) (adapters.LogComplaintInput, string) {
	if k := unknownParam(req.Params, paramCaseID); k != "" {
		return adapters.LogComplaintInput{}, "UNKNOWN_PARAMETER"
	}
	caseID, raw := targetCase(req)
	if raw != "" {
		return adapters.LogComplaintInput{}, raw
	}
	return adapters.LogComplaintInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, CaseID: caseID, Timeout: timeout}, ""
}
