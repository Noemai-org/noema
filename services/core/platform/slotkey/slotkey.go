// Package slotkey forms the key of an effect slot (A1086, A1054, A1049; INV-31, INV-03; REQ-EXE-009, REQ-CAP-006): one function of two values, the slot family the capability's descriptor
// declares (`governed_write.slot_key.family`) and the evidence-resolved subject reference of the original that is corrected. Two capabilities that can correct the same original share a family,
// so they share one key; a second correction of that original meets the slot's unique key in the database (migration 0049) and cannot be a second effect.
//
// The key is the same whoever asks, however the request is worded and on whichever channel: the agent, the channel, the request text, the capability id and the epoch are not arguments, so none
// of them can reach the key (A1054). The subject reference is the one the Evidence Layer resolved; a value taken from model output or user text is not a subject reference and is never passed.
//
// May import: the standard library. Must never: import a power, a model or a connector, name a vertical or a pack id, or read the clock.
package slotkey

import (
	"errors"
	"strings"
)

// MaxLen is the longest key the connector contract and migration 0049 accept (common.v2 SlotKey).
const MaxLen = 200

// ErrKey is the refusal of a family or subject that cannot form a key. The text is fixed and carries no value.
var ErrKey = errors.New("slotkey: the family and the subject do not form an effect slot key")

// separator joins the family and the subject. The family never holds it, so the pair is recovered from the key and two different pairs never meet at one key.
const separator = ":"

// Derive returns family + ":" + subjectRef. The family is letters, digits, `_`, `.` and `-` (a pack id has no separator); the subject reference is those and `:` and `|` (a resource
// reference has `:`); neither is empty and the key is at most MaxLen characters. Anything else is ErrKey and no key.
func Derive(family, subjectRef string) (string, error) {
	if family == "" || subjectRef == "" || !onlyOf(family, false) || !onlyOf(subjectRef, true) {
		return "", ErrKey
	}
	key := family + separator + subjectRef
	if len(key) > MaxLen {
		return "", ErrKey
	}
	return key, nil
}

// onlyOf reports whether every character is one the connector contract allows in a slot key; withSeparators also allows `:` and `|`.
func onlyOf(s string, withSeparators bool) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == '-':
			return false
		case withSeparators && (r == ':' || r == '|'):
			return false
		}
		return true
	}) < 0
}

// ForOccurrence returns the key of one occurrence of an effect on a resource (ING-10, A1923). Stub: the occurrence is not yet part of the key.
func ForOccurrence(family, resourceRef, occurrenceRef string) (string, error) {
	return Derive(family, resourceRef)
}
