package disclosure

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/bundle"
)

// RED STUB (REC-15, A1025): the types are the shape the tests name; the functions are not built yet.

// Format is the disclosure document format.
const Format = "noema/record-disclosure/v1"

// ErrShort: the events found are not exactly the range asked for.
var ErrShort = errors.New("disclosure: the bundle does not hold every event of the range")

var errNotBuilt = errors.New("disclosure: not built")

// Event is one disclosed event.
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

// Document is a disclosure bundle.
type Document struct {
	Format   string      `json:"format"`
	TenantID string      `json:"tenant_id"`
	Head     bundle.Head `json:"head"`
	Events   []Event     `json:"events"`
}

// Allowlist returns the payload members that may leave, by event type.
func Allowlist() map[string][]string { return nil }

// Disclose cuts a bundle down to a Document.
func Disclose(b bundle.Bundle) (Document, error) { return Document{}, errNotBuilt }
