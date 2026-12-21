package main

// BEN-39 P6b, the Architect's rulings A1679 and A1684 (REQ-TRU-011, REQ-INT-001, REQ-API-001; INV-01, INV-02, INV-12, INV-14, AGENT-16): the composition of Mode 2's
// admission and run from the core's own parts.

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// proposalPartsIn is what Mode 2's admission and run are composed from: the Understanding half's packs, the orchestrator's Recorder, the Record reader, the
// investigation workers and the write runner of Mode 1, and the proposal journal's run hold.
type proposalPartsIn struct {
	Env     Env
	Clock   clock.Clock
	Packs   *packRegistry
	Rec     *orchestratorRecorder
	Records reconstruct.TenantDBs
	Starter *turnStarter
	Runner  proposalTurnRunner
	Hold    runHold
}

// composeProposalParts is not built yet: Mode 2's admission and run are not composed.
func composeProposalParts(proposalPartsIn) (proposalgateway.Admitter, proposalgateway.Runner, error) {
	return nil, nil, errors.New("cmd/core: Mode 2's admission and run are not composed")
}

// proposalAdmission is not built yet.
func proposalAdmission(*packRegistry, proposalgateway.TenantStores) proposalgateway.Admission {
	return proposalgateway.Admission{}
}
