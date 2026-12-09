// Package disclosure cuts one tenant's exported Record bundle down to the range an incident disclosure needs and shows only what an allowlist names (REC-15, N12; REQ-AUD-004; INV-21, INV-12,
// AGENT-13; ruling A1025). It works on the REC-12 bundle document and does no I/O. Redaction is an allowlist, never a pattern: see Disclose. The earlier digit-run mask is removed (A1040).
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
