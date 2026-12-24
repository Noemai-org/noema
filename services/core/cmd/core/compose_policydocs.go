package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// PCK-06 (A1958; REQ-AUD-003): the policy versions the core holds, for the control references the reconstruction shows beside an applied rule. They come from the bytes of the packs it loaded, with
// the hash a publication of the same document carries, so the reconstruction can prove from the Record that the held document is the published one. Nothing in Trust reads them.

// heldPolicyDocuments are the policy documents of the pack source's pack and of every pack of the tenants' sets.
func heldPolicyDocuments(env Env, source PackSource, sets map[string]packset.Set) ([]reconstruct.PolicyDocument, error) {
	packs, err := servedPacks(env, source, sets)
	if err != nil {
		return nil, err
	}
	raws := make([][]byte, len(packs))
	for i, p := range packs {
		raws[i] = p.PackBytes()
	}
	return policyDocuments(raws)
}

// policyDocuments reads the policy of each pack. A pack whose rules carry no reference has nothing to show and is left out.
func policyDocuments(packs [][]byte) ([]reconstruct.PolicyDocument, error) {
	var out []reconstruct.PolicyDocument
	for _, raw := range packs {
		var top struct {
			Policy json.RawMessage `json:"policy"`
		}
		var doc struct {
			ID      string `json:"policy_id"`
			Version string `json:"version"`
			Rules   []struct {
				ID          string   `json:"rule_id"`
				ControlRefs []string `json:"control_refs"`
			} `json:"rules"`
		}
		if json.Unmarshal(raw, &top) != nil || json.Unmarshal(top.Policy, &doc) != nil {
			return nil, errors.New("cmd/core: a loaded pack's policy cannot be read for its control references")
		}
		refs := map[string][]string{}
		for _, r := range doc.Rules {
			if len(r.ControlRefs) > 0 {
				refs[r.ID] = r.ControlRefs
			}
		}
		if len(refs) == 0 {
			continue
		}
		hash, err := policy.DocumentHash(top.Policy)
		if err != nil {
			return nil, fmt.Errorf("cmd/core: a loaded pack's policy has no document hash: %w", err)
		}
		out = append(out, reconstruct.PolicyDocument{PolicyID: doc.ID, Version: doc.Version, DocumentHash: hash, ControlRefs: refs})
	}
	return out, nil
}
