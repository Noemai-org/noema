package main

import (
	"context"
	"encoding/json"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_slot_facts.go gives the Recorder the slot of a governed step (A1116, A1086; REQ-CAP-006, REQ-EXE-009, INV-37). The slot family of a capability is the one its descriptor declares
// (`governed_write.slot_key.family`), read once from the verified pack; the grant of such a step is then a decision-grant.v2 whose slot key slotkey.Derive forms from that family and the
// step's evidence-resolved target. Nothing here reads a request member, and nothing here knows an industry or a country (INV-14).

// firstSlotEpoch is the epoch of a slot that has not been held before: a grant for a new slot names epoch 1. The epoch of a slot released and taken again is the recovery path's (a later
// slice); a grant naming a stale epoch reserves nothing, so a wrong value fails closed (INV-37).
const firstSlotEpoch = 1

// slotFamilies reads, from the pack's capability descriptors, the slot family of each governed capability, by capability ID. A capability with no `governed_write` has no entry. A governed
// capability with no ID or no family, or an ID the pack repeats, is an error with fixed text and no pack content: a missing family is never guessed.
func slotFamilies(pack []byte) (map[string]string, error) {
	var doc struct {
		Capabilities []struct {
			ID            string `json:"capability_id"`
			GovernedWrite *struct {
				SlotKey struct {
					Family string `json:"family"`
				} `json:"slot_key"`
			} `json:"governed_write"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		return nil, inputsFail("the pack's capabilities cannot be read", err)
	}
	out := map[string]string{}
	seen := map[string]bool{}
	for _, c := range doc.Capabilities {
		if c.ID == "" || seen[c.ID] {
			return nil, inputsFail("a capability of the pack has no id, or repeats one", nil)
		}
		seen[c.ID] = true
		if c.GovernedWrite == nil {
			continue
		}
		if c.GovernedWrite.SlotKey.Family == "" {
			return nil, inputsFail("a governed capability of the pack names no slot family", nil)
		}
		out[c.ID] = c.GovernedWrite.SlotKey.Family
	}
	return out, nil
}

// slotSteps is the StepFactSource that adds the slot of a governed step to the facts its inner source gives.
type slotSteps struct {
	Inner    trustport.StepFactSource
	Families map[string]string // capability id to slot family
}

var _ trustport.StepFactSource = slotSteps{}

func (s slotSteps) StepFacts(ctx context.Context, snap trustport.SealedSnapshot, st intake.RecordStep) (trustport.RecordStepFacts, error) {
	f, err := s.Inner.StepFacts(ctx, snap, st)
	if err != nil {
		return trustport.RecordStepFacts{}, err
	}
	if family, ok := s.Families[st.CapabilityID]; ok {
		f.Slot = &trustport.SlotFacts{Family: family, Epoch: firstSlotEpoch}
	}
	return f, nil
}
