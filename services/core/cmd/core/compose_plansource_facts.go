package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// compose_plansource_facts.go reads the facts of a plan step that belong to the capability's descriptor (STM-01; A943, A984, A891, interim; REQ-CAP-006, REQ-EXE-001, REQ-STM-001;
// INV-03, INV-14, INV-31; AGENT-16): whether the capability has an adapter binding, the timeout the descriptor's limits give, whether the write is conditional, and the descriptor's
// own `governed_write` member (capability-descriptor.v3). The step is a governed write exactly when that member is present: the reader sets the flag from it and from nothing else, and the
// plan source then holds the flag to the member (a disagreement refuses the step). It holds no number and no default: a descriptor with no timeout is an error.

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
func (f descriptorStepFacts) StepFacts(ctx context.Context, capabilityID string) (planStepFacts, error) {
	if err := ctx.Err(); err != nil {
		return planStepFacts{}, errStepFacts
	}
	d, ok := f.byID[capabilityID]
	if !ok || d.Limits == nil || d.Limits.TimeoutMs <= 0 {
		return planStepFacts{}, errStepFacts
	}
	out := planStepFacts{AdapterExists: d.AdapterBinding != nil && !d.Prohibited, TimeoutMS: d.Limits.TimeoutMs,
		Conditional: d.ConcurrencyControl != nil && *d.ConcurrencyControl == contracts.EnumsV1ConcurrencyControlCONDITIONALWRITE}
	if d.AdapterBinding != nil {
		out.ConnectorRef, out.ConnectorCommand = d.AdapterBinding.ConnectorRef, d.AdapterBinding.Command // the connector and command whose qualification the tier gate reads (REQ-EXE-010)
		if m := d.AdapterBinding.MinConnectorTier; m != nil {
			if d.GovernedWrite != nil { // two minimums: neither is chosen (the schema and the pack's load refuse the pair too)
				return planStepFacts{}, errStepFacts
			}
			out.MinConnectorTier = string(*m)
		}
	}
	if d.RevalidationReads != nil {
		for _, r := range *d.RevalidationReads {
			out.RevalidationReads = append(out.RevalidationReads, r.Name) // the pack's declared order (A1207 (5))
		}
	}
	if d.GovernedWrite != nil {
		g := *d.GovernedWrite
		out.Governed, out.GovernedWrite = &g, true
		out.SubjectParam = string(g.SlotKey.Subject) // the input parameter that names the original (capability-descriptor.v3, slot_key.subject): the key's subject of a governed write (A916)
	}
	return out, nil
}
