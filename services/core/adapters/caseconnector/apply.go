package caseconnector

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func defect(raw string) adapters.WriteResult {
	return adapters.WriteResult{Class: adapters.ClassDefect, RawCode: raw}
}

// Apply is ApplyReport without the report: the contract's own operation.
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	answer, _, _, _ := c.ApplyReport(ctx, req)
	return answer
}

// ApplyReport makes at most one write and answers in the contract's words, with the class and the raw code the transport saw beside it.
func (c *Connector) ApplyReport(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) (contracts.ActionConnectorV1ApplyResponse, string, string, bool) {
	w := defect("CONNECTOR_NOT_CONFIGURED")
	if c.sys.Clock != nil {
		w = c.write(ctx, req)
	}
	return c.answer(req.Command, w), string(w.Class), w.RawCode, w.KeyCollision
}

// write checks the request and calls the port once. A request it cannot make is a defect and no call (REQ-CAP-002): an unknown parameter, a missing one, one of another type, a subject that is not
// the grant's, or a conditional write with no version.
func (c *Connector) write(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) adapters.WriteResult {
	allowed, known := map[string][]string{
		CommandCreate:    {paramTransactionRef, paramReasonCode, paramCreatedByIntent, paramEpoch, paramOwnerQueue, paramPriority},
		CommandRoute:     {paramCaseID, paramReasonCode, paramOwnerQueue}, // the reason code builds the write's key only (A1314) and is not sent
		CommandEvidence:  {paramCaseID, paramPayload, paramReasonCode},
		CommandComplaint: {paramCaseID},
	}[req.Command]
	needsRecords := req.Command == CommandEvidence || req.Command == CommandComplaint
	switch {
	case !strings.HasPrefix(string(req.SchemaVersion), "1."):
		return defect("UNSUPPORTED_CONTRACT_VERSION")
	case !known || req.Command != c.command || c.sys.Case == nil || (needsRecords && c.sys.Records == nil):
		return defect("NO_ADAPTER_FOR_CAPABILITY")
	case hasUnknown(req.Params, allowed):
		return defect("UNKNOWN_PARAMETER")
	}
	switch req.Command {
	case CommandCreate:
		return c.create(ctx, req)
	case CommandRoute:
		return c.route(ctx, req)
	case CommandEvidence:
		id, payload := required(req, paramCaseID), required(req, paramPayload)
		if id == "" || payload == "" {
			return defect("MISSING_PARAMETER")
		}
		return c.sys.Records.AppendEvidence(ctx, adapters.AppendEvidenceInput{IdempotencyKey: string(req.IdempotencyKey), TenantID: string(req.TenantId), CaseID: id, Payload: payload, Timeout: c.timeout})
	}
	id := required(req, paramCaseID)
	if id == "" {
		return defect("MISSING_PARAMETER")
	}
	return c.sys.Records.LogComplaint(ctx, adapters.LogComplaintInput{IdempotencyKey: string(req.IdempotencyKey), TenantID: string(req.TenantId), CaseID: id, Timeout: c.timeout})
}

func (c *Connector) create(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) adapters.WriteResult {
	ref, reason, intent := required(req, paramTransactionRef), required(req, paramReasonCode), required(req, paramCreatedByIntent)
	epoch, ok := epochOf(req.Params[paramEpoch])
	if ref == "" || reason == "" || intent == "" || !ok {
		return defect("MISSING_PARAMETER")
	}
	queue, ok1 := text(req.Params[paramOwnerQueue])
	priority, ok2 := text(req.Params[paramPriority])
	if !ok1 || !ok2 {
		return defect("PARAMETER_INVALID")
	}
	if ref != string(req.SubjectRef) {
		return defect("SUBJECT_MISMATCH") // never a write about another subject than the grant's (A886)
	}
	return c.sys.Case.CreateCase(ctx, adapters.CreateCaseInput{IdempotencyKey: string(req.IdempotencyKey), TenantID: string(req.TenantId), PrincipalID: c.principal, TransactionRef: ref,
		ReasonCode: reason, CreatedByIntent: intent, Epoch: epoch, OwnerQueue: queue, Priority: priority, Timeout: c.timeout})
}

func (c *Connector) route(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) adapters.WriteResult {
	id, queue := required(req, paramCaseID), required(req, paramOwnerQueue)
	if id == "" || queue == "" {
		return defect("MISSING_PARAMETER")
	}
	if req.ExpectedVersion == "" || req.ExpectedVersion == noVersion {
		return defect("CONDITIONAL_WRITE_WITHOUT_EXPECTED_VERSION")
	}
	return c.sys.Case.RouteCase(ctx, adapters.RouteCaseInput{TenantID: string(req.TenantId), CaseID: id, OwnerQueue: queue, ExpectedVersionToken: req.ExpectedVersion,
		IdempotencyKey: string(req.IdempotencyKey), Timeout: c.timeout})
}

// required is a parameter that is text, or "" when it is absent, empty or of another type.
func required(req contracts.ActionConnectorV1ApplyRequest, name string) string {
	s, _ := text(req.Params[name])
	return s
}

func hasUnknown(params map[string]Param, allowed []string) bool {
	for name := range params {
		known := false
		for _, a := range allowed {
			known = known || a == name
		}
		if !known {
			return true
		}
	}
	return false
}

var (
	effectRefRe = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,128}\z`)
	refusalRe   = regexp.MustCompile(`\A[A-Z][A-Z0-9_]{1,63}\z`)
)

// answer is the contract's words for what the port reported. An effect is claimed only with a reference; an acknowledgement without one is an unknown outcome (REQ-EXE-007).
func (c *Connector) answer(command string, w adapters.WriteResult) contracts.ActionConnectorV1ApplyResponse {
	switch w.Class {
	case adapters.ClassAck2xx, adapters.ClassDuplicate409:
		if !effectRefRe.MatchString(w.ExternalAck) {
			return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
		}
		e := contracts.ActionConnectorV1Effect{Command: command, EffectRef: w.ExternalAck, AppliedAt: c.appliedAt(w)}
		if w.Class == adapters.ClassDuplicate409 || strings.HasSuffix(w.RawCode, ":REPLAY") {
			return encode(contracts.ActionConnectorV1ApplyResponseOption2{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "DUPLICATE", Existing: e})
		}
		return encode(contracts.ActionConnectorV1ApplyResponseOption1{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "APPLIED", Effect: e})
	case adapters.ClassVersionConflict:
		current := w.CurrentVersionToken
		if current == "" || len(current) > 256 {
			current = noVersion // the target did not say which
		}
		return encode(contracts.ActionConnectorV1ApplyResponseOption3{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "VERSION_CONFLICT", CurrentVersion: current})
	case adapters.ClassRejected4xx, adapters.ClassDuplicateCreate, adapters.ClassDefect:
		return encode(contracts.ActionConnectorV1ApplyResponseOption4{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "REFUSED", Code: refusal(w)})
	case adapters.ClassTimeout:
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT)
	case adapters.ClassConnectionReset:
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET)
	case adapters.ClassServer5xx:
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR)
	}
	if strings.HasSuffix(w.RawCode, ":UNRECOGNISED") {
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE)
}

// refusal is the word of a refusal: the target's own code, or the class when the target gave none.
func refusal(w adapters.WriteResult) string {
	if w.Class == adapters.ClassDuplicateCreate {
		return string(adapters.ClassDuplicateCreate)
	}
	_, code, found := strings.Cut(w.RawCode, ":")
	if !found {
		code = w.RawCode
	}
	if !refusalRe.MatchString(code) {
		return "TARGET_REJECTED"
	}
	return code
}

// appliedAt is the target's own time of the effect when the record has one, and otherwise the time the answer was seen (a route has none).
func (c *Connector) appliedAt(w adapters.WriteResult) contracts.CommonV1Timestamp {
	said := ""
	switch {
	case w.Evidence != nil:
		said = w.Evidence.AttachedAt
	case w.Complaint != nil:
		said = w.Complaint.LoggedAt
	case w.Case != nil && c.command == CommandCreate:
		said = w.Case.CreatedAt
	}
	return c.stampOr(said)
}

func (c *Connector) stampOr(said string) contracts.CommonV1Timestamp {
	if stampRe.MatchString(said) {
		return contracts.CommonV1Timestamp(said)
	}
	return stamp(c.sys.Clock.Now())
}

func encode(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("caseconnector: a contract type does not marshal: " + err.Error()) // the types are generated structs of strings
	}
	return raw
}

func unknown(class contracts.ActionConnectorV1ApplyResponseOption5TransportClass) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption5{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "TRANSPORT_UNKNOWN", TransportClass: class})
}
