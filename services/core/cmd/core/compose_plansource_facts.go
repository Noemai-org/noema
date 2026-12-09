package main

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// compose_plansource_facts.go reads the facts of a plan step that belong to the capability's descriptor (STM-01; A943, A984, A891, interim; REQ-CAP-006, REQ-EXE-001, REQ-STM-001;
// INV-03, INV-14, INV-31; AGENT-16): whether the capability has an adapter binding, the timeout the descriptor's limits give, whether the write is conditional, and the descriptor's
// own `governed_write` member (capability-descriptor.v3). The step is a governed write exactly when that member is present: the reader sets the flag from it and from nothing else, and the
// plan source then holds the flag to the member (a disagreement refuses the step). It holds no number and no default: a descriptor with no timeout is an error.
//
// It also gives the idempotency key's fields (PERD 27.2; A1046; REQ-EXE-001, REQ-EXE-012). The descriptor's `idempotency.key_fields` names which inputs its key has; each named input has
// one source and a name with none is a refusal, never an empty value: the subject is the admitted intent's resolved subject (`transaction_id` and `subject_ref`), the logical action is the
// capability's ID (the receipt's logical action is held to it, outcome/request), the case reason is the step's own `reason_code` param, the policy scope is the grant's policy id (not its
// version) and the epoch is the admitted intent's logical resolution epoch. A field the key does not name is left empty. The attempt is never a field. The case-reason param name and the
// logical action are the smallest safe reading of PERD 27.2 (AGENT-02; status/STM-01-compose-plan-source.md): a wrong reading splits or merges logical actions, and a merge voids the
// second write, so it never writes twice.

// errStepFacts is the descriptor reader's refusal; the text is fixed and carries no value.
var errStepFacts = errors.New("cmd/core: the capability's step facts cannot be read from its descriptor")

// descriptorStepFacts is planStepFactsReader over the descriptors of the verified pack.
type descriptorStepFacts struct {
	byID map[string]contracts.CapabilityDescriptorV3
}

var _ planStepFactsReader = descriptorStepFacts{}

// stepFactsFromDescriptors indexes the descriptors by capability ID. A descriptor with no ID and a repeated ID are errors: two descriptors for one capability have no one answer.
func stepFactsFromDescriptors(ds []contracts.CapabilityDescriptorV3) (planStepFactsReader, error) {
	byID := make(map[string]contracts.CapabilityDescriptorV3, len(ds))
	for _, d := range ds {
		id := string(d.CapabilityId)
		if _, dup := byID[id]; id == "" || dup {
			return nil, errStepFacts
		}
		byID[id] = d
	}
	return descriptorStepFacts{byID: byID}, nil
}

// StepFacts gives the facts of the capability's descriptor. A capability with no descriptor, a cancelled context and a descriptor with no positive timeout are an error.
func (f descriptorStepFacts) StepFacts(ctx context.Context, req stepFactsRequest) (planStepFacts, error) {
	if err := ctx.Err(); err != nil {
		return planStepFacts{}, errStepFacts
	}
	d, ok := f.byID[req.CapabilityID]
	if !ok || d.Limits == nil || d.Limits.TimeoutMs <= 0 {
		return planStepFacts{}, errStepFacts
	}
	keys, err := keyFieldsOf(d, req)
	if err != nil {
		return planStepFacts{}, err
	}
	out := planStepFacts{KeyFields: keys, AdapterExists: d.AdapterBinding != nil, TimeoutMS: d.Limits.TimeoutMs,
		Conditional: d.ConcurrencyControl != nil && *d.ConcurrencyControl == contracts.EnumsV1ConcurrencyControlCONDITIONALWRITE}
	if d.GovernedWrite != nil {
		g := *d.GovernedWrite
		out.Governed, out.GovernedWrite = &g, true
	}
	return out, nil
}

// caseReasonParam is the step param that carries the case reason (PERD 27.2): the pack's action graph names it `reason_code`.
const caseReasonParam = "reason_code"

// keyFieldsOf derives the key fields the descriptor's key names. A descriptor with no key, a name outside PERD 27.2, an input with no source and a policy version that is not
// "policy_id@version" are errors. tenant_id and principal_id are the controller's own (the grant's and the session's), not the plan's.
func keyFieldsOf(d contracts.CapabilityDescriptorV3, req stepFactsRequest) (controller.KeyFields, error) {
	if d.Idempotency == nil {
		return controller.KeyFields{}, errStepFacts
	}
	named := make(map[string]bool, len(d.Idempotency.KeyFields))
	for _, n := range d.Idempotency.KeyFields {
		switch n {
		case "tenant_id", "principal_id", "transaction_id", "subject_ref", "logical_action", "reason_code", "policy_scope", "logical_resolution_epoch":
			named[n] = true
		default:
			return controller.KeyFields{}, errStepFacts
		}
	}
	policyID, version, ok := strings.Cut(req.PolicyVersion, "@")
	if !ok || policyID == "" || version == "" || !named["policy_scope"] || !named["logical_action"] || !named["logical_resolution_epoch"] || req.Epoch < 1 {
		return controller.KeyFields{}, errStepFacts
	}
	out := controller.KeyFields{LogicalAction: req.CapabilityID, PolicyScope: policyID, LogicalResolutionEpoch: strconv.Itoa(req.Epoch)}
	if named["transaction_id"] || named["subject_ref"] {
		if req.SubjectRef == "" {
			return controller.KeyFields{}, errStepFacts
		}
		out.TransactionID = req.SubjectRef
	}
	if named["reason_code"] {
		reason, ok := req.Params[caseReasonParam].(string)
		if !ok || reason == "" {
			return controller.KeyFields{}, errStepFacts
		}
		out.ReasonCode = reason
	}
	return out, nil
}
