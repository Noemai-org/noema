// Package disclosure cuts one tenant's exported Record bundle down to the range an incident disclosure needs and masks what AGENT-13 forbids showing (REC-15, N12; REQ-AUD-004;
// INV-21, INV-12, AGENT-13). It works on the REC-12 bundle document and does no I/O.
package disclosure

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/record/bundle"
)

// Errors of a disclosure. Their text names no tenant, event or value.
var (
	// ErrRange: the range is empty, inverted or outside the bundle.
	ErrRange = errors.New("disclosure: the range is not inside the bundle")
	// ErrBreak: two neighbouring events of the range do not chain, so the range is not one stretch of the Record.
	ErrBreak = errors.New("disclosure: the range crosses a chain break")
	// ErrPayload: a payload is not a JSON document and cannot be masked.
	ErrPayload = errors.New("disclosure: a payload cannot be read for redaction")
)

// SelectRange returns the events of the bundle from sequence number from to to, both included, with the head set to the last of them. It is not built yet.
func SelectRange(b bundle.Bundle, from, to int64) (bundle.Bundle, error) {
	return bundle.Bundle{}, errors.New("disclosure: SelectRange is not built")
}

// Redact returns the bundle with every payload masked: a run of eight or more digits shows only its last four, and nothing else about the event changes. It is not built yet.
func Redact(b bundle.Bundle) (bundle.Bundle, error) {
	return bundle.Bundle{}, errors.New("disclosure: Redact is not built")
}
