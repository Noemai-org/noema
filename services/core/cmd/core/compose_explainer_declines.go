package main

// The refusals the served packs word at an intent node that has no outcome (UND-07, US-10, PUS-03): the node of a request a pack does not cover. The nodes and the reasons are the packs' own data
// (INV-14); a pack that words none adds none, and its refusal is then given without a sentence, as before.

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// declinesOf is, for each node with no outcome of the configured pack and of every pack of the tenants' sets, the reason codes its templates word.
func declinesOf(templates explanation.Templates, pack []byte, sets map[string]packset.Set) (map[string]map[string]bool, error) {
	docs := [][]byte{pack}
	for _, set := range sets {
		for _, l := range set.Loaded() {
			if raw, ok := set.Member(l.Ref, "pack"); ok {
				docs = append(docs, raw)
			}
		}
	}
	out := map[string]map[string]bool{}
	for _, raw := range docs {
		var doc struct {
			Nodes []struct {
				ID       string            `json:"node_id"`
				Outcomes []json.RawMessage `json:"outcome_definitions"`
			} `json:"intent_nodes"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, errors.New("cmd/core: the intent nodes of a pack cannot be read")
		}
		for _, n := range doc.Nodes {
			if reasons := templates.ExplainableRejects(n.ID); len(n.Outcomes) == 0 && len(reasons) > 0 {
				out[n.ID] = reasons
			}
		}
	}
	return out, nil
}
