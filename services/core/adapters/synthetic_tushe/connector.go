package synthetic_tushe

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/ports"
)

// Capability IDs of the fintech pack that act on mock-case (packs/fintech_v1.json). They are data in the pack. They are named here, in the connector, because this connector is the
// implementation of exactly these four descriptors, and in the fixture bindings below; the core never names them (A1071, INV-14).
const (
	CapCreateEscalationCase = "fin.cap.create_escalation_case"
	CapRouteToInternalOwner = "fin.cap.route_to_internal_owner"

	// The two append-only capabilities of EXE-05 slice 2 (ruling A157): evidence and a complaint reference on a case. The complaint is dispatched only as a create conditional on the case having no
	// complaint (If-None-Match: *), because it is CONDITIONAL_WRITE and irreversible and E7 alone cannot close the race between two executions: the target's atomic create is the guard
	// (ruling A185, noema#537; EXE-09). The Security Reviewer's P1 on noema#491 removed it until then.
	CapRecordInvestigationEvidence = "fin.cap.record_investigation_evidence"
	CapLogComplaintReference       = "fin.cap.log_complaint_reference"
)

// FixtureBindings is the binding of the four capability ids above to the four archetypes, each of the class NO_VALUE_TRANSFER: the mock-case writes move no value (BD-08). It stands in for
// the pack's own binding until `pack.v3` carries it (A1071, D5; OD in docs/open-decisions.md). The composition reads the pack; tests and the benchmark profile read this.
func FixtureBindings() ports.Bindings {
	b, err := ports.NewBindings(map[string]ports.Binding{
		CapCreateEscalationCase:        {Archetype: ports.CreateWorkItem, Class: ports.NoValueTransfer},
		CapRouteToInternalOwner:        {Archetype: ports.RouteWorkItem, Class: ports.NoValueTransfer},
		CapRecordInvestigationEvidence: {Archetype: ports.AppendEvidence, Class: ports.NoValueTransfer},
		CapLogComplaintReference:       {Archetype: ports.LogReference, Class: ports.NoValueTransfer},
	})
	if err != nil {
		panic("synthetic_tushe: the fixture bindings are refused: " + err.Error())
	}
	return b
}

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

// Facts a failed revalidation names (the descriptors' revalidation_reads, PERD REQ-EXE-003).
const (
	FactCaseStatus  = "case_status"
	FactCaseVersion = "case_version"
	FactOpenCases   = "open_cases"
	// FactExistingComplaint: a complaint reference is already logged for the case (the descriptor's `existing_complaint_reference`).
	FactExistingComplaint = "existing_complaint_reference"
)

// CaseConnector is the ActionConnector and the TargetRecordReader of mock-case. It makes exactly one client call per Perform and never retries (REQ-EXE-006): the answer is reported as a
// transport class and Execution classifies it (REQ-EXE-007). A parameter it does not know, one it lacks, and a conditional write sent without an expected version are defects, never calls
// (REQ-CAP-002, REQ-EXE-004).
//
// Records is the evidence and complaint half of mock-case. With none, APPEND_EVIDENCE and LOG_REFERENCE are not supported and no call is made.
//
// Not revalidated here: `subject_resource.status` of create_escalation_case. It is a read of the bank ledger, which is Tushe-dependent work the Founder paused on 25 Oct 2026; the
// revalidation of that fact is added with the ledger adapter.
type CaseConnector struct {
	Case    adapters.Case
	Records adapters.CaseRecords
}

var (
	_ ports.ActionConnector    = CaseConnector{}
	_ ports.TargetRecordReader = CaseConnector{}
)

// Supports implements ports.ActionConnector.
func (c CaseConnector) Supports(a ports.Archetype) bool {
	switch a {
	case ports.CreateWorkItem, ports.RouteWorkItem:
		return c.Case != nil
	case ports.AppendEvidence, ports.LogReference:
		return c.Records != nil
	}
	return false
}

func noCall(raw string) ports.ActionResult {
	return ports.ActionResult{Class: ports.ClassDefect, RawCode: raw}
}

func fromWrite(w adapters.WriteResult) ports.ActionResult {
	return ports.ActionResult{Class: w.Class, ExternalAck: w.ExternalAck, RawCode: w.RawCode, KeyCollision: w.KeyCollision}
}

// Perform implements ports.ActionConnector.
func (c CaseConnector) Perform(ctx context.Context, req ports.ActionRequest) ports.ActionResult {
	if !c.Supports(req.Archetype) {
		return noCall(ports.RawCodeNoAdapter)
	}
	switch req.Archetype {
	case ports.CreateWorkItem:
		in, raw := createInput(req)
		if raw != "" {
			return noCall(raw)
		}
		return fromWrite(c.Case.CreateCase(ctx, in))
	case ports.RouteWorkItem:
		in, raw := routeInput(req)
		if raw != "" {
			return noCall(raw)
		}
		return fromWrite(c.Case.RouteCase(ctx, in))
	case ports.AppendEvidence:
		in, raw := evidenceInput(req)
		if raw != "" {
			return noCall(raw)
		}
		return fromWrite(c.Records.AppendEvidence(ctx, in))
	case ports.LogReference:
		in, raw := complaintInput(req)
		if raw != "" {
			return noCall(raw)
		}
		return fromWrite(c.Records.LogComplaint(ctx, in))
	}
	return noCall(ports.RawCodeNoAdapter)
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

func createInput(req ports.ActionRequest) (adapters.CreateCaseInput, string) {
	p := req.Params
	if k := unknownParam(p, paramTransactionRef, paramReasonCode, paramCreatedByIntent, paramEpoch, paramOwnerQueue, paramPriority); k != "" {
		return adapters.CreateCaseInput{}, "UNKNOWN_PARAMETER"
	}
	txRef, ok1 := strParam(p, paramTransactionRef)
	reason, ok2 := strParam(p, paramReasonCode)
	intent, ok3 := strParam(p, paramCreatedByIntent)
	epoch, ok4 := p[paramEpoch].(int64)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return adapters.CreateCaseInput{}, "MISSING_PARAMETER"
	}
	queue, _ := p[paramOwnerQueue].(string)
	priority, _ := p[paramPriority].(string)
	return adapters.CreateCaseInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, PrincipalID: req.PrincipalID, TransactionRef: txRef,
		ReasonCode: reason, CreatedByIntent: intent, Epoch: epoch, OwnerQueue: queue, Priority: priority, Timeout: req.Timeout}, ""
}

func routeInput(req ports.ActionRequest) (adapters.RouteCaseInput, string) {
	p := req.Params
	if k := unknownParam(p, paramOwnerQueue); k != "" {
		return adapters.RouteCaseInput{}, "UNKNOWN_PARAMETER"
	}
	queue, ok := strParam(p, paramOwnerQueue)
	if !ok || req.TargetRef == "" {
		return adapters.RouteCaseInput{}, "MISSING_PARAMETER"
	}
	if len(req.ExpectedVersionTokens) != 1 || req.ExpectedVersionTokens[0] == "" {
		return adapters.RouteCaseInput{}, "CONDITIONAL_WRITE_WITHOUT_EXPECTED_VERSION"
	}
	return adapters.RouteCaseInput{TenantID: req.TenantID, CaseID: req.TargetRef, OwnerQueue: queue, ExpectedVersionToken: req.ExpectedVersionTokens[0], Timeout: req.Timeout}, ""
}

// targetCase returns the case a record capability acts on: the plan's case_id, which must be the grant's target, so a plan cannot spend a grant for one case on another (INV-03). The
// second result is the defect code, "" when there is none.
func targetCase(req ports.ActionRequest) (string, string) {
	caseID, ok := strParam(req.Params, paramCaseID)
	if !ok || req.TargetRef == "" {
		return "", "MISSING_PARAMETER"
	}
	if caseID != req.TargetRef {
		return "", "TARGET_MISMATCH"
	}
	return caseID, ""
}

func evidenceInput(req ports.ActionRequest) (adapters.AppendEvidenceInput, string) {
	if k := unknownParam(req.Params, paramCaseID, paramPayload); k != "" {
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
	return adapters.AppendEvidenceInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, CaseID: caseID, Payload: payload, Timeout: req.Timeout}, ""
}

func complaintInput(req ports.ActionRequest) (adapters.LogComplaintInput, string) {
	if k := unknownParam(req.Params, paramCaseID); k != "" {
		return adapters.LogComplaintInput{}, "UNKNOWN_PARAMETER"
	}
	caseID, raw := targetCase(req)
	if raw != "" {
		return adapters.LogComplaintInput{}, raw
	}
	return adapters.LogComplaintInput{IdempotencyKey: req.IdempotencyKey, TenantID: req.TenantID, CaseID: caseID, Timeout: req.Timeout}, ""
}

// Revalidate implements ports.TargetRecordReader. It re-reads exactly what the descriptors of the four capabilities name, fresh, and compares it with what the grant was issued against. Any read
// that cannot be made is an error, which the controller turns into a void grant (REVALIDATION_UNAVAILABLE); an unreadable answer is never a pass.
func (c CaseConnector) Revalidate(ctx context.Context, req ports.RevalidationRequest) (ports.Revalidation, error) {
	// The three Case reads need the case client; the complaint read needs the records half too (a connector with none cannot revalidate a complaint, and the controller voids the grant).
	if c.Case == nil || (req.Archetype == ports.LogReference && c.Records == nil) {
		return ports.Revalidation{}, fmt.Errorf("synthetic_tushe: no client to revalidate archetype %q", req.Archetype)
	}
	switch req.Archetype {
	case ports.RouteWorkItem:
		return c.route(ctx, req)
	case ports.CreateWorkItem:
		return c.create(ctx, req)
	case ports.AppendEvidence:
		return c.caseStatus(ctx, req)
	case ports.LogReference:
		return c.complaint(ctx, req)
	}
	return ports.Revalidation{}, fmt.Errorf("synthetic_tushe: no revalidation for archetype %q", req.Archetype)
}

// route: the case still exists, is open or routed, and holds the version token the grant was issued against.
func (c CaseConnector) route(ctx context.Context, req ports.RevalidationRequest) (ports.Revalidation, error) {
	if len(req.ExpectedVersionTokens) != 1 {
		return ports.Revalidation{}, errors.New("synthetic_tushe: a conditional write needs exactly one expected version")
	}
	rec, err := c.Case.GetCase(ctx, req.TenantID, req.TargetRef)
	if err != nil {
		return ports.Revalidation{}, err
	}
	var changed []string
	if rec.Status != "OPEN" && rec.Status != "ROUTED" {
		changed = append(changed, FactCaseStatus)
	}
	if rec.VersionToken != req.ExpectedVersionTokens[0] {
		changed = append(changed, FactCaseVersion)
	}
	return ports.Revalidation{Passed: len(changed) == 0, ChangedFacts: changed}, nil
}

// create: no open or routed case exists for this principal and transaction in this resolution epoch (the case-dedupe rule of the graph's precondition). A case an earlier attempt of the same
// action may have created therefore fails the revalidation: the answer to an unknown outcome is to verify by key, not to write again. An incomplete page proves nothing, so it is an error
// and not a pass.
func (c CaseConnector) create(ctx context.Context, req ports.RevalidationRequest) (ports.Revalidation, error) {
	txRef, ok := strParam(req.Params, paramTransactionRef)
	if !ok {
		return ports.Revalidation{}, errors.New("synthetic_tushe: the plan step has no transaction_ref")
	}
	page, err := c.Case.FindCases(ctx, adapters.CaseQuery{TenantID: req.TenantID, PrincipalID: req.PrincipalID, TransactionRef: txRef})
	if err != nil {
		return ports.Revalidation{}, err
	}
	if !page.Complete {
		return ports.Revalidation{}, errors.New("synthetic_tushe: the case list is incomplete, so absence cannot be concluded")
	}
	epoch, _ := req.Params[paramEpoch].(int64)
	for _, rec := range page.Items {
		if (rec.Status == "OPEN" || rec.Status == "ROUTED") && rec.Epoch == epoch {
			return ports.Revalidation{Passed: false, ChangedFacts: []string{FactOpenCases}}, nil
		}
	}
	return ports.Revalidation{Passed: true}, nil
}

// caseStatus is the one read of the evidence capability: the case still exists and is open or routed. A case that cannot be read is an error.
func (c CaseConnector) caseStatus(ctx context.Context, req ports.RevalidationRequest) (ports.Revalidation, error) {
	rec, err := c.Case.GetCase(ctx, req.TenantID, req.TargetRef)
	if err != nil {
		return ports.Revalidation{}, err
	}
	if rec.Status != "OPEN" && rec.Status != "ROUTED" {
		return ports.Revalidation{Passed: false, ChangedFacts: []string{FactCaseStatus}}, nil
	}
	return ports.Revalidation{Passed: true}, nil
}

// complaint: the case is open or routed and holds no complaint. This is the first line against a second complaint, not the guard: a rival can write between this read and the write, and the
// target's conditional create (If-None-Match: *) refuses it atomically (A185). An incomplete page proves nothing and is an error, not a pass.
func (c CaseConnector) complaint(ctx context.Context, req ports.RevalidationRequest) (ports.Revalidation, error) {
	base, err := c.caseStatus(ctx, req)
	if err != nil {
		return ports.Revalidation{}, err
	}
	page, err := c.Records.FindComplaints(ctx, adapters.RecordQuery{TenantID: req.TenantID, CaseID: req.TargetRef})
	if err != nil {
		return ports.Revalidation{}, err
	}
	if !page.Complete {
		return ports.Revalidation{}, errors.New("synthetic_tushe: the complaint list is incomplete, so absence cannot be concluded")
	}
	changed := base.ChangedFacts
	if len(page.Items) > 0 {
		changed = append(changed, FactExistingComplaint)
	}
	return ports.Revalidation{Passed: len(changed) == 0, ChangedFacts: changed}, nil
}

// FindByKey implements ports.TargetRecordReader: the cases an idempotency key created, in the tenant (read-only).
func (c CaseConnector) FindByKey(ctx context.Context, tenantID, idempotencyKey string) (ports.TargetPage, error) {
	if c.Case == nil {
		return ports.TargetPage{}, errors.New("synthetic_tushe: no case client")
	}
	page, err := c.Case.FindCases(ctx, adapters.CaseQuery{TenantID: tenantID, IdempotencyKey: idempotencyKey})
	if err != nil {
		return ports.TargetPage{}, err
	}
	out := ports.TargetPage{Complete: page.Complete, Items: make([]ports.TargetRecord, 0, len(page.Items))}
	for _, r := range page.Items {
		out.Items = append(out.Items, ports.TargetRecord{Ref: r.CaseID, Reference: r.Reference, Status: r.Status, OwnerQueue: r.OwnerQueue, VersionToken: r.VersionToken,
			IdempotencyKey: r.IdempotencyKey, TenantID: r.TenantID})
	}
	return out, nil
}
