package main

import (
	"encoding/json"
	"errors"
	"slices"
)

// contradictsPriorTurn is the flag of a turn that gives another value to something said before (PERD 20.3; PUS-08, EC-C01).
const contradictsPriorTurn = "CONTRADICTS_PRIOR_TURN"

// contradictionFlagOf is the flag the core itself raises on such a follow-up (INP-01; A320, A404), or "" when the pack does not list it: then the core raises nothing the pack does not know.
func contradictionFlagOf(pack []byte) (string, error) {
	var doc struct {
		Understanding struct {
			Material []string `json:"material_flags"`
		} `json:"understanding"`
	}
	if json.Unmarshal(pack, &doc) != nil {
		return "", errors.New("cmd/core: the pack's flags cannot be read")
	}
	if !slices.Contains(doc.Understanding.Material, contradictsPriorTurn) {
		return "", nil
	}
	return contradictsPriorTurn, nil
}

// settledByChoice is settledFlags with the contradiction flag: a person who chose from the options after a contradicting message has said which one they mean (INP-01, PUS-08).
func settledByChoice(packs *packRegistry) func(tenantID, intentNode string) []string {
	flags := settledFlags(packs)
	return func(tenantID, intentNode string) []string {
		out := flags(tenantID, intentNode)
		parts, ok := packs.PartsOf(tenantID, intentNode)
		if !ok {
			return out
		}
		if flag, err := contradictionFlagOf(parts.Pack); err == nil && flag != "" { // only a pack that lists the flag settles it; one that does not, or that cannot be read, settles none (INV-14)
			out = append(out, flag)
		}
		return out
	}
}
