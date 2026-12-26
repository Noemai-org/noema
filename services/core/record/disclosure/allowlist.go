package disclosure

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/bundle"
)

// Format is the disclosure document: one stretch of one tenant's Record, cut down to what an allowlist names (REC-15; ruling A1025). It is not a record bundle and bundle.Verify refuses it.
const Format = "noema/record-disclosure/v1"

// ErrShort: the events found are not exactly the range asked for (SR P2 on noema#1167).
var ErrShort = errors.New("disclosure: the bundle does not hold every event of the range")

// Event is one disclosed event. These are its only members, and the names are the allowlist of the event itself (ruling A1025: any field not on the allowlist is removed entirely): the chain position and
// the hashes, which are carried exactly as the Record holds them; the event type and the emitter, which are closed vocabularies; and the payload members the payload allowlist names. The hashed body, the
// principal (actor), the object reference, the correlation ID, the schema version and the signature are not carried: the body and the signature cannot be shown without the principal and the references they
// contain, and a body cannot be edited without breaking its hash.
//
// Payload is the JSON object of the allowed members, or null when none is left or the event stored none. Redacted is true exactly when a stored payload lost content, so its payload_hash no longer
// covers what is shown: the hash is carried, the content is not verifiable.
type Event struct {
	Seq         int64           `json:"seq"`
	EventID     string          `json:"event_id"`
	PrevHash    string          `json:"prev_hash"`
	Hash        string          `json:"hash"`
	EventType   string          `json:"event_type"`
	WrittenBy   string          `json:"written_by"`
	PayloadHash string          `json:"payload_hash"`
	Payload     json.RawMessage `json:"payload"`
	Redacted    bool            `json:"redacted"`
}

// SignaturesNotChecked is Document.Signatures: the events' signatures are not carried (see Event), so nothing in a disclosure shows who signed the Record.
const SignaturesNotChecked = "NOT_CHECKED"

// Document is a disclosure: one tenant's events of a range, in chain order, and the head of the range (the newest event). Signatures is always SignaturesNotChecked: whoever reads the document,
// with no tool, sees that it carries the chain and no signature check (A1753: "the document says so").
type Document struct {
	Format     string      `json:"format"`
	TenantID   string      `json:"tenant_id"`
	Signatures string      `json:"signatures"`
	Head       bundle.Head `json:"head"`
	Events     []Event     `json:"events"`
}

// payloadMembers is the payload allowlist (ruling A1025): per event type, the top-level payload members that may leave. It is data and the only rule: a member is shown if it is listed here and removed
// otherwise, whatever it holds, and a listed member is shown as stored, never masked. An event type that is not a key has no member that may leave.
//
// This is the smallest default (AGENT-02), for the Architect to widen or confirm: the two event types that show a failed control and the version in force, and only members whose values are an enum or a
// typed ID by their contract, so a listed value cannot be free text or a personal identifier. DECISION_MADE: decision_id, decision_outcome (the DecisionOutcome enum), policy_version (the pattern of
// decision-record.v2) and reason_codes (the reason catalogue codes). VERDICT: verdict (the Verdict enum) and verdict_id. The payloads of the Record events are not fixed by a contract (PERD 32.2, v1.34:
// "the payload of each ... not decided here"); these member names are the ones record/trust/recorder writes and record/reconstruct reads.
var payloadMembers = map[string][]string{
	"DECISION_MADE": {"decision_id", "decision_outcome", "policy_version", "reason_codes"},
	"VERDICT":       {"verdict", "verdict_id"},
}

// Allowlist returns a copy of the payload allowlist: event type to the payload members that may leave.
func Allowlist() map[string][]string {
	out := make(map[string][]string, len(payloadMembers))
	for et, ms := range payloadMembers {
		out[et] = append([]string(nil), ms...)
	}
	return out
}

// Disclose returns the bundle as a Document. Each event keeps its chain position, hashes, type and emitter exactly as stored; its payload keeps only the members the allowlist lists for its event type
// and every other member is removed entirely: nothing about it is inspected, counted or masked, so no value, however it is written, can get through by shape. A payload that is not a JSON document is
// ErrPayload; one that is JSON but not an object is removed whole. The bundle given is not edited.
func Disclose(b bundle.Bundle) (Document, error) {
	doc := Document{Format: Format, TenantID: b.TenantID, Signatures: SignaturesNotChecked, Head: b.Head, Events: make([]Event, len(b.Events))}
	for i, e := range b.Events {
		de := Event{Seq: e.Seq, EventID: e.EventID, PrevHash: e.PrevHash, Hash: e.Hash, EventType: e.EventType, WrittenBy: e.WrittenBy, PayloadHash: e.PayloadHash, Payload: json.RawMessage("null")}
		if e.Payload != nil {
			shown, lost, err := allowed(e.EventType, *e.Payload)
			if err != nil {
				return Document{}, err
			}
			if shown != nil {
				de.Payload = shown
			}
			de.Redacted = lost
		}
		doc.Events[i] = de
	}
	return doc, nil
}

// allowed returns the payload cut down to the members listed for the event type (nil when none is left) and whether anything was removed.
func allowed(eventType, payload string) (json.RawMessage, bool, error) {
	if !json.Valid([]byte(payload)) {
		return nil, false, ErrPayload
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &members); err != nil || members == nil {
		return nil, true, nil // valid JSON that is not an object: nothing in it is listed
	}
	kept := map[string]json.RawMessage{}
	for _, name := range payloadMembers[eventType] {
		if v, ok := members[name]; ok {
			kept[name] = bytes.Clone(v)
		}
	}
	lost := len(kept) != len(members)
	if len(kept) == 0 {
		return nil, lost, nil
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return nil, false, ErrPayload
	}
	return out, lost, nil
}
