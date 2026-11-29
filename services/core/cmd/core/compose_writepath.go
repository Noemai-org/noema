package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// writePathSeams are the parts of the write path that other lanes still build. A nil one is a named gap with fixed text, never a stand-in. Red stub (A788): not built.
type writePathSeams struct {
	Dispatcher  controller.Dispatcher
	Revalidator controller.Revalidator
	Intents     ledger.IntentSource
	Plans       ledger.PlanSource
	Verifier    orchestrator.Verifier
}

// writePathIn is what the composition gives the write path. Red stub (A788): not built.
type writePathIn struct {
	Env        Env
	Clock      clock.Clock
	IDs        chain.IDSource
	Parts      *executionParts
	Components Components
	Keys       KeyLoader
	Pack       PackSource
	Seams      writePathSeams
}

// writePath is the composed write path: the Execution side and the gaps of what is not built.
type writePath struct {
	side *executionSide
	gaps []string
}

func buildWritePath(ctx context.Context, in writePathIn) (*writePath, error) {
	return &writePath{gaps: []string{"write path: not built"}}, nil
}

// Ports gives the write ports of the Surfaces seam.
func (w *writePath) Ports(c Components) orchestrator.WritePorts { return orchestrator.WritePorts{} }

// Gaps are the lines /readyz names after the plain component names.
func (w *writePath) Gaps() []string { return w.gaps }

// surfaceSeamsWith gives the Surfaces seams the write path's ports unless the seams already carry a Write of their own (a test's or another lane's). Red stub (A788): not built.
func surfaceSeamsWith(s SurfaceSeams, w *writePath) SurfaceSeams { return s }
