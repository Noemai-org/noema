package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/outcome/handoff"
)

// handoffArrivals is one round of the handoffs that arrived, for the watch's cadence (EXE-18; A1869, A1891). Not built yet: this commit is the failing test's.
type handoffArrivals struct {
	Verifiers map[string]*handoff.Verifier
	Ends      escalationEnds
}

// SweepDue does nothing yet.
func (a handoffArrivals) SweepDue(context.Context, string, int) error { return nil }
