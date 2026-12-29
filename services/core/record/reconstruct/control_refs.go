package reconstruct

import (
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// controlRefsLabel is the label every control reference is shown with (A1754, A1958): it points to a control and claims nothing.
const controlRefsLabel = "reference, not a claim"

const (
	evPolicyEvaluated = "POLICY_EVALUATED"
	evPolicyPublished = "POLICY_PUBLISHED"
)

// PolicyDocument is one policy version the core holds, with the hash of its document and the control references of its rules (PCK-06, A1958).
type PolicyDocument struct {
	PolicyID, Version, DocumentHash string
	ControlRefs                     map[string][]string // rule ID to its references; a rule with none is absent
}

// heldAsPublished is, for each POLICY_EVALUATED event, the held document of the version it names, when that document is the one published: the tenant's own verified chain holds, before the event, a
// POLICY_PUBLISHED of the same policy, version and document hash. An event with no such document is absent, and no other version stands in for it.
func heldAsPublished(rows []chain.Row, held []PolicyDocument) (map[string]PolicyDocument, error) {
	out := map[string]PolicyDocument{}
	if len(held) == 0 {
		return out, nil
	}
	published := map[string]string{} // "<policy_id>@<version>" to the document hash, as the chain has it so far
	for _, r := range rows {
		if (r.EventType != evPolicyEvaluated && r.EventType != evPolicyPublished) || r.Payload == nil {
			continue
		}
		v, err := decode(*r.Payload)
		if err != nil {
			return nil, err
		}
		p, _ := v.(map[string]any)
		if r.EventType == evPolicyPublished {
			id, _ := p["policy_id"].(string)
			version, _ := p["version"].(string)
			published[id+"@"+version], _ = p["document_hash"].(string)
			continue
		}
		version, _ := p["policy_version"].(string)
		for _, d := range held {
			if d.DocumentHash != "" && d.PolicyID+"@"+d.Version == version && published[version] == d.DocumentHash {
				out[r.EventID] = d
			}
		}
	}
	return out, nil
}

// withControlRefs puts, after the item of each policy version, one item for each applied rule that has references: the rule, its references and the label. It cites the event that names the rule. A
// reference is masked like any other string (A331).
func withControlRefs(items []item, docs map[string]PolicyDocument) ([]item, error) {
	if len(docs) == 0 {
		return items, nil
	}
	out := make([]item, 0, len(items))
	for _, it := range items {
		out = append(out, it)
		event, _ := it.value["record_event_id"].(string)
		doc, ok := docs[event]
		if !ok || it.section != secPolicy {
			continue
		}
		facts, _ := it.value["facts"].(map[string]any)
		rules, ok := facts["rule_ids"].([]string)
		if !ok { // the projection serves a policy item's rule IDs as a list of strings; any other form is a defect to show, not a rule with no references (INV-10)
			return nil, projErr("the rule IDs of the policy item of %s are not a list of strings", event)
		}
		for _, rule := range rules {
			refs := doc.ControlRefs[rule]
			if len(refs) == 0 {
				continue
			}
			list := make([]any, len(refs))
			for i, r := range refs {
				list[i] = r
			}
			served, err := fact("control_refs", list, nil)
			if err != nil {
				return nil, err
			}
			out = append(out, item{secPolicy, map[string]any{"record_event_id": event, "object_ref": it.value["object_ref"], "basis": basisRule,
				"facts": map[string]any{"control_refs_of": rule, "control_refs": served, "control_refs_label": controlRefsLabel}}})
		}
	}
	return out, nil
}
