package trustpack

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// packdoc.go reads the verified pack bytes as one document whatever its major (STM-01; A1046, A943, A984, A869, interim; REQ-CAP-006, REQ-STM-001; INV-14, INV-16). A pack.v1 carries its
// descriptors at capability-descriptor.v2 and a pack.v2 at capability-descriptor.v3 (the same members, with `governed_write` and `adapter_binding` added and `revalidation_reads` typed).
// The adapters read the members they share through packDoc; the registry takes the v2 form of every descriptor, so a v3 descriptor is given to it without the two added members and with each
// `revalidation_reads` entry as its name, and the v3 descriptors themselves are kept for DescriptorsV3. Any other major is refused whole.

type packDoc struct {
	PackID, PackVersion string
	IntentNodes         []contracts.IntentNodeV1
	TrustProfiles       []contracts.TrustProfileV1
	// Capabilities are the descriptors in the form the registry takes.
	Capabilities []contracts.CapabilityDescriptorV2
	// V3 are the descriptors as a pack.v2 wrote them; nil for a pack.v1.
	V3               []contracts.CapabilityDescriptorV3
	Rules            []policyRule
	HandoffRoutes    []handoffRoute
	ActionGraphFiles *[]string
	// CaseReasons are the codes of the pack's `case_reasons`, in the pack's order; nil when the pack lists none.
	CaseReasons []string
}

type policyRule struct {
	Effect    string
	AppliesTo []string
	Params    *map[string]json.RawMessage
}

type handoffRoute struct {
	ReasonCode, OwnerQueue string
	IntentNodes            *[]string
}

// decodePack decodes the pack bytes by the major of their schema_version.
func decodePack(raw []byte) (packDoc, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return packDoc{}, fmt.Errorf("the pack does not decode: %w", err)
	}
	switch {
	case strings.HasPrefix(head.SchemaVersion, "1."):
		var doc contracts.PackV1
		if err := strictDecode(raw, &doc); err != nil {
			return packDoc{}, fmt.Errorf("the pack does not decode: %w", err)
		}
		return fromV1(doc), nil
	case strings.HasPrefix(head.SchemaVersion, "2."):
		var doc contracts.PackV2
		if err := strictDecode(raw, &doc); err != nil {
			return packDoc{}, fmt.Errorf("the pack does not decode: %w", err)
		}
		return fromV2(doc)
	}
	return packDoc{}, fmt.Errorf("the pack's schema major is not one this core reads")
}

func fromV1(doc contracts.PackV1) packDoc {
	out := packDoc{PackID: string(doc.PackId), PackVersion: string(doc.PackVersion), IntentNodes: doc.IntentNodes, TrustProfiles: doc.TrustProfiles, Capabilities: doc.Capabilities, ActionGraphFiles: doc.ActionGraphFiles}
	if doc.CaseReasons != nil {
		for _, c := range *doc.CaseReasons {
			out.CaseReasons = append(out.CaseReasons, c.Code)
		}
	}
	for _, r := range doc.Policy.Rules {
		pr := policyRule{Effect: string(r.Effect), AppliesTo: ids(r.AppliesTo)}
		if r.Params != nil {
			m := make(map[string]json.RawMessage, len(*r.Params))
			for k, v := range *r.Params {
				m[k] = json.RawMessage(v)
			}
			pr.Params = &m
		}
		out.Rules = append(out.Rules, pr)
	}
	if doc.HandoffRoutes != nil {
		for _, h := range *doc.HandoffRoutes {
			out.HandoffRoutes = append(out.HandoffRoutes, handoffRoute{ReasonCode: string(h.ReasonCode), OwnerQueue: h.OwnerQueue, IntentNodes: h.IntentNodes})
		}
	}
	return out
}

func fromV2(doc contracts.PackV2) (packDoc, error) {
	out := packDoc{PackID: string(doc.PackId), PackVersion: string(doc.PackVersion), IntentNodes: doc.IntentNodes, TrustProfiles: doc.TrustProfiles, V3: doc.Capabilities, ActionGraphFiles: doc.ActionGraphFiles}
	for _, d := range doc.Capabilities {
		v2, err := descriptorV2Of(d)
		if err != nil {
			return packDoc{}, err
		}
		out.Capabilities = append(out.Capabilities, v2)
	}
	if doc.CaseReasons != nil {
		for _, c := range *doc.CaseReasons {
			out.CaseReasons = append(out.CaseReasons, c.Code)
		}
	}
	for _, r := range doc.Policy.Rules {
		pr := policyRule{Effect: string(r.Effect), AppliesTo: ids(r.AppliesTo)}
		if r.Params != nil {
			m := make(map[string]json.RawMessage, len(*r.Params))
			for k, v := range *r.Params {
				m[k] = json.RawMessage(v)
			}
			pr.Params = &m
		}
		out.Rules = append(out.Rules, pr)
	}
	if doc.HandoffRoutes != nil {
		for _, h := range *doc.HandoffRoutes {
			out.HandoffRoutes = append(out.HandoffRoutes, handoffRoute{ReasonCode: string(h.ReasonCode), OwnerQueue: h.OwnerQueue, IntentNodes: h.IntentNodes})
		}
	}
	return out, nil
}

func ids(in []contracts.CommonV1PackId) []string {
	out := make([]string, len(in))
	for i, id := range in {
		out[i] = string(id)
	}
	return out
}

// descriptorV2Of is the v2 form of a v3 descriptor: the same members less `governed_write` and `adapter_binding`, with `revalidation_reads` as the names it lists. It is the registry's view
// only; nothing a v3 descriptor declares is lost, because DescriptorsV3 returns the v3 descriptor itself.
func descriptorV2Of(d contracts.CapabilityDescriptorV3) (contracts.CapabilityDescriptorV2, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return contracts.CapabilityDescriptorV2{}, packErr("a descriptor cannot be read: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return contracts.CapabilityDescriptorV2{}, packErr("a descriptor cannot be read: %v", err)
	}
	delete(m, "governed_write")
	delete(m, "adapter_binding")
	if d.RevalidationReads != nil {
		names := make([]string, 0, len(*d.RevalidationReads))
		for _, r := range *d.RevalidationReads {
			names = append(names, r.Name)
		}
		b, _ := json.Marshal(names)
		m["revalidation_reads"] = b
	}
	flat, err := json.Marshal(m)
	if err != nil {
		return contracts.CapabilityDescriptorV2{}, packErr("a descriptor cannot be read: %v", err)
	}
	var out contracts.CapabilityDescriptorV2
	if err := json.Unmarshal(flat, &out); err != nil {
		return contracts.CapabilityDescriptorV2{}, packErr("a descriptor cannot be read at v2: %v", err)
	}
	return out, nil
}

// NodesAndProfiles are the intent nodes and trust profiles of verified pack bytes, read at the major the bytes carry. It refuses, with ErrPack, bytes that do not decode and a major
// this core does not read.
func NodesAndProfiles(raw []byte) ([]contracts.IntentNodeV1, []contracts.TrustProfileV1, error) {
	doc, err := decodePack(raw)
	if err != nil {
		return nil, nil, packErr("%v", err)
	}
	return doc.IntentNodes, doc.TrustProfiles, nil
}
