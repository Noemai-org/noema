package main

import (
	"github.com/Noemai-org/noema/services/core/platform/priorityrouting"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

// compose_slapriorities.go gives T12 the pack's priority routing (TRU-06; REQ-TRU-006; A640, A644, A660; INV-14, INV-16): the bytes the manifest pinned, parsed by platform/priorityrouting. It
// holds no phase, priority or queue of its own.

// packPriorities is the pack's priority routing as trust/clocks reads it.
type packPriorities struct{ table *priorityrouting.Table }

var _ clocks.PriorityLookup = packPriorities{}

// Lookup gives what a phase routes to; false for a phase the pack does not list.
func (p packPriorities) Lookup(phase string) (clocks.Entry, bool) {
	e, ok := p.table.Lookup(phase)
	return clocks.Entry{Priority: clocks.Priority(e.Priority), OwnerQueue: e.OwnerQueue}, ok
}

// prioritiesOf parses the pinned member. None pinned gives none (the caller names the gap); one that is present and unusable is an error, and its text carries no value.
func prioritiesOf(member []byte) (clocks.PriorityLookup, error) {
	if len(member) == 0 {
		return nil, nil
	}
	table, err := priorityrouting.Parse(member)
	if err != nil {
		return nil, inputsFail("the pack's priority routing is not usable", err)
	}
	return packPriorities{table: table}, nil
}
