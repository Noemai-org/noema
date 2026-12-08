// Package disclosure cuts one tenant's exported Record bundle down to the range an incident disclosure needs and shows only what an allowlist names (REC-15, N12; REQ-AUD-004; INV-21, INV-12,
// AGENT-13; ruling A1025). It works on the REC-12 bundle document and does no I/O. Redaction is an allowlist, never a pattern: see Disclose. Redact, the earlier digit-run mask, stays for the moment and
// is deprecated.
package disclosure

import (
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Noemai-org/noema/services/core/record/bundle"
)

// Errors of a disclosure. Their text names no tenant, event or value.
var (
	// ErrRange: the range is empty, inverted or outside the bundle.
	ErrRange = errors.New("disclosure: the range is not inside the bundle")
	// ErrBreak: two neighbouring events of the range do not chain, so the range is not one stretch of the Record.
	ErrBreak = errors.New("disclosure: the range crosses a chain break")
	// ErrPayload: a payload is not a JSON document and cannot be read for redaction.
	ErrPayload = errors.New("disclosure: a payload cannot be read for redaction")
)

// SelectRange returns the events of the bundle from sequence number from to to, both included, with the head set to the last of them. The events are copied, never edited. The range must be whole:
// exactly to-from+1 events, the first is from, the last is to, none missing at either end or between (ErrShort), and they must chain (ErrBreak). A range that starts after sequence 1 is a
// true stretch of the Record, but bundle.Verify cannot check it offline (it wants the chain from sequence 1); Verify of this package can, over the carried hashes.
func SelectRange(b bundle.Bundle, from, to int64) (bundle.Bundle, error) {
	if from < 1 || to < from || to > b.Head.Seq {
		return bundle.Bundle{}, ErrRange
	}
	var picked []bundle.Event
	for _, e := range b.Events {
		if e.Seq >= from && e.Seq <= to {
			picked = append(picked, e)
		}
	}
	if int64(len(picked)) != to-from+1 {
		return bundle.Bundle{}, ErrShort
	}
	for i, e := range picked {
		if e.Seq != from+int64(i) {
			return bundle.Bundle{}, ErrShort
		}
	}
	for i := 1; i < len(picked); i++ {
		if picked[i].PrevHash != picked[i-1].Hash {
			return bundle.Bundle{}, ErrBreak
		}
	}
	last := picked[len(picked)-1]
	return bundle.Bundle{Format: b.Format, TenantID: b.TenantID, Head: bundle.Head{Seq: last.Seq, Hash: last.Hash}, Events: picked}, nil
}

var (
	jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	longDigits = regexp.MustCompile(`[0-9]{8,}`)
)

// mask shows the last four digits of a run of eight or more digits (AGENT-13).
func mask(run string) string { return "****" + run[len(run)-4:] }

// Redact returns the bundle with every payload masked. Deprecated (ruling A1025): this is pattern matching, and it lets identifiers through (a run of five to seven digits, a JSON number, digits split by a
// separator, names, free text), and an edited payload no longer matches its payload_hash. Nothing in the core calls it; Disclose is the redaction. It is kept only until the Architect confirms its removal
// together with its tests. The rest of this comment is what it did: every payload masked: inside a JSON string, a run of eight or more digits shows only its last four. Nothing else about an event changes, and the bundle given
// is not edited.
func Redact(b bundle.Bundle) (bundle.Bundle, error) {
	out := b
	out.Events = make([]bundle.Event, len(b.Events))
	for i, e := range b.Events {
		if e.Payload != nil {
			if !json.Valid([]byte(*e.Payload)) {
				return bundle.Bundle{}, ErrPayload
			}
			masked := jsonString.ReplaceAllStringFunc(*e.Payload, func(s string) string { return longDigits.ReplaceAllStringFunc(s, mask) })
			e.Payload = &masked
		}
		out.Events[i] = e
	}
	return out, nil
}
