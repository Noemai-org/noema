package main

import (
	"context"
	"encoding/json"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_questions.go tells Trust what the tenant's packs can ask a person (AMB-02, A1971, A757; REQ-AMB-004, REQ-AMB-007; INV-14, INV-16). It reads the same texts, in the same bound locale and with the
// same check of what may be shown, as the events feed: so Trust never records a question the feed would then withhold for its words.

// slotAsk is one slot of a node as the pack declares it, with the key of its question ("" when it has none).
type slotAsk struct {
	name, key string
	kind      contracts.IntentSlotV2SlotType
}

// spokenKinds are the slot types that must be heard well (REQ-AMB-007): an amount, a party and a time.
var spokenKinds = map[contracts.IntentSlotV2SlotType]bool{contracts.IntentSlotV2SlotTypeQuantity: true, contracts.IntentSlotV2SlotTypeParty: true, contracts.IntentSlotV2SlotTypeTimeRef: true}

// packQuestions answers from the words of each tenant. A tenant whose packs give no usable words has none, and everything it cannot ask is a handoff.
type packQuestions map[string]questionWords

var _ intake.PackQuestions = packQuestions{}

func (p packQuestions) Worded(_ context.Context, tenantID, key string) (bool, error) {
	w := p[tenantID]
	text, err := w.texts.Question(w.locale, key)
	return err == nil && showable(text, maxTextRunes), nil // the one error is that there is no text
}

func (p packQuestions) SlotQuestion(ctx context.Context, tenantID, intentNode, slot string) (string, error) {
	for _, s := range p[tenantID].asks[intentNode] {
		if s.name != slot || s.key == "" {
			continue
		}
		if ok, err := p.Worded(ctx, tenantID, s.key); err != nil || !ok {
			return "", err
		}
		return s.key, nil
	}
	return "", nil
}

func (p packQuestions) KeySlots(_ context.Context, tenantID, intentNode string) ([]string, error) {
	var out []string
	for _, s := range p[tenantID].asks[intentNode] {
		if spokenKinds[s.kind] {
			out = append(out, s.name)
		}
	}
	return out, nil
}

// slotAsks reads the slots of every node of a tenant's set, in the pack's order. A node two packs declare is an error: whose question it is is not guessed.
func slotAsks(set packset.Set) (map[string][]slotAsk, error) {
	out := map[string][]slotAsk{}
	for _, ref := range set.Refs() {
		raw, ok := set.Member(ref, "pack")
		if !ok {
			return nil, errQuestionTypes
		}
		var doc struct {
			Nodes []struct {
				ID    string `json:"node_id"`
				Slots []struct {
					Name string                         `json:"name"`
					Type contracts.IntentSlotV2SlotType `json:"type"`
					Key  string                         `json:"question_key"`
				} `json:"slots"`
			} `json:"intent_nodes"`
		}
		if json.Unmarshal(raw, &doc) != nil {
			return nil, errQuestionTypes
		}
		for _, n := range doc.Nodes {
			if _, dup := out[n.ID]; dup && n.ID != "" {
				return nil, errQuestionTypes
			}
			for _, s := range n.Slots {
				out[n.ID] = append(out[n.ID], slotAsk{name: s.Name, key: s.Key, kind: s.Type})
			}
		}
	}
	return out, nil
}
