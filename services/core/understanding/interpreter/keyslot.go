package interpreter

import (
	"bytes"
	"encoding/json"
	"slices"
)

// lowKeySlotSpeech is the ambiguity flag of REQ-AMB-007. The packs list it as material, and Trust reads any flag of an intent as unresolved.
const lowKeySlotSpeech = "KEY_SLOT_LOW_ASR_CONFIDENCE"

// maxConfidenceBP is certainty in basis points (intent-slot.v2 BasisPoints), the bound of the scale and not a threshold.
const maxConfidenceBP = 10000

// keySlotTypes are the slot types of the key slots of REQ-AMB-007: an amount is a Quantity, a counterparty a Party, a time a TimeRef. The gate holds each slot to the type the pack gives it, so a
// model cannot rename a key slot's type to escape the rule.
var keySlotTypes = map[string]bool{"Quantity": true, "Party": true, "TimeRef": true}

// withSpeechConfidence adds the low-confidence flag to the proposal of a spoken turn unless the proposal shows that every key slot was heard at or above the threshold (REQ-AMB-007, REQ-VOI-003,
// INV-02). It only adds: a flag the model raised stays. A document or a list of flags the gate will refuse is returned as it is, so nothing is repaired.
func withSpeechConfidence(doc []byte, thresholdBP int) ([]byte, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(doc, &top) != nil || top == nil {
		return doc, nil
	}
	raw, ok := top["ambiguity_flags"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || heardWell(top, thresholdBP) {
		return doc, nil
	}
	var flags []string
	if json.Unmarshal(raw, &flags) != nil {
		return doc, nil
	}
	if !slices.Contains(flags, lowKeySlotSpeech) {
		flags = append(flags, lowKeySlotSpeech)
	}
	slices.Sort(flags)
	out, err := json.Marshal(flags)
	if err != nil {
		return nil, err
	}
	top["ambiguity_flags"] = out
	return json.Marshal(top)
}

// heardWell is true only when a threshold is configured, the proposal agrees that the turn was spoken, the confidence of the whole utterance (the minimum over its tokens, A228) reaches the threshold,
// and so does the confidence of every key slot the proposal carries. The utterance's value also covers a key slot the model left out. Anything missing or unreadable is not heard well.
func heardWell(top map[string]json.RawMessage, thresholdBP int) bool {
	if thresholdBP <= 0 {
		return false
	}
	var source map[string]json.RawMessage
	var channel string
	if json.Unmarshal(top["source"], &source) != nil || json.Unmarshal(source["channel"], &channel) != nil || channel != "voice" || !reaches(source["asr_confidence"], thresholdBP) {
		return false
	}
	var slots map[string]map[string]json.RawMessage
	if json.Unmarshal(top["slots"], &slots) != nil {
		return false
	}
	for _, slot := range slots {
		var kind string
		if json.Unmarshal(slot["type"], &kind) != nil || keySlotTypes[kind] && !reaches(slot["confidence"], thresholdBP) {
			return false
		}
	}
	return true
}

// reaches reports whether raw is a confidence on the scale at or above the threshold; an absent value, null, a fraction, text or a number off the scale does not.
func reaches(raw json.RawMessage, thresholdBP int) bool {
	var bp *int
	return json.Unmarshal(raw, &bp) == nil && bp != nil && *bp >= thresholdBP && *bp <= maxConfidenceBP
}
