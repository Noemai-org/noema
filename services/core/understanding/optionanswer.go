package understanding

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// AMB-03 (REQ-AMB-005, PUS-01; INV-02, INV-06, INV-12): the answer to a question about a set of candidates joins the intent as Intent Object v(N+1), as a SLOT answer does. The reference is the one
// Trust's candidate read gave for the option the person chose, never a value from the request or a model.

// SupersedeWithReference builds the raw document of the next version of an admitted intent in which one Resource slot names ref, or, with an empty ref ("none of these"), names no target. Unlike
// SupersedeWithSlot it replaces the slot: the question was asked because the slot was not settled. The person's own words (`surface_form`) stay; the model's confidence does not, because the value
// is no longer the model's. setID is the candidate set the question was about. A slot of another type is ErrSlotAnswer. settled are
// the pack's ambiguity flags that say the reference is not settled: a named reference settles them, so they go (A1969); any other flag stays, and so do all of them for "none of these".
func SupersedeWithReference(prev AdmittedIntent, slot, setID, ref string, now time.Time, settled ...string) ([]byte, error) {
	doc, err := objectOf(prev.JSON())
	if err != nil {
		return nil, err
	}
	slots, ok := doc["slots"].(map[string]any)
	if !ok || slot == "" || setID == "" {
		return nil, ErrSlotAnswer
	}
	next := map[string]any{"type": "Resource", "candidates_ref": setID, "status": "AMBIGUOUS"}
	if raw, held := slots[slot]; held {
		old, ok := raw.(map[string]any)
		if !ok || old["type"] != "Resource" {
			return nil, ErrSlotAnswer
		}
		if words, ok := old["surface_form"]; ok {
			next["surface_form"] = words
		}
	}
	if ref != "" {
		next["status"], next["resolved_ref"] = "RESOLVED", ref
		if flags, ok := doc["ambiguity_flags"].([]any); ok {
			doc["ambiguity_flags"] = slices.DeleteFunc(flags, func(f any) bool { name, _ := f.(string); return slices.Contains(settled, name) })
		}
	}
	slots[slot] = next
	return nextVersion(prev, doc, now)
}

// FromInput names the recorded input a version was made from (`source.raw_ref`) in its raw document: an answer that came as a message of its own is made from that message (AMB-03, A219). The
// reference is the core's, never the person's.
func FromInput(doc []byte, rawRef string) ([]byte, error) {
	m, err := objectOf(doc)
	if err != nil {
		return nil, err
	}
	source, ok := m["source"].(map[string]any)
	if !ok || rawRef == "" {
		return nil, ErrSlotAnswer
	}
	source["raw_ref"] = rawRef
	out, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSlotAnswer, err)
	}
	return out, nil
}
