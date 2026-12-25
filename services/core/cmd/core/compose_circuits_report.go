package main

import (
	"log/slog"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// The two sides a circuit guards, as the start-up line names them.
const (
	circuitSideWrites = "writes"
	circuitSideReads  = "reads"
)

// The parts of the served packs that can be missing, as the start-up line names them.
const (
	circuitPartPack       = "served_pack"
	circuitPartDescriptor = "descriptor_limits"
	circuitPartPolicy     = "execution_limits_file"
	circuitPartReads      = "evidence_sources_read_capability"
)

// reportCircuitLimits writes one start-up warning for a side whose calls, or some of them, have no circuit (CAP-01, REQ-CAP-003; the review of noema#1548), and names the missing part. The
// limits are the packs' own: none is chosen here (AGENT-16). It decides nothing, and says nothing when every served pack has its limits.
func reportCircuitLimits(log *slog.Logger, side string, packs []*trustpack.Pack, l *circuitLimits) {
	if part := circuitPartMissing(packs, l); part != "" {
		warnNoCircuit(log, side, part)
	}
}

// warnNoCircuit is the one warning; a nil logger writes none.
func warnNoCircuit(log *slog.Logger, side, part string) {
	if log == nil {
		return
	}
	log.Warn("no circuit guards some or all calls: a target that is down is called again each time until the part is in the pack", "side", side, "part", part)
}

func circuitPartMissing(packs []*trustpack.Pack, l *circuitLimits) string {
	if len(packs) == 0 {
		return circuitPartPack
	}
	for _, p := range packs {
		if _, ok := p.DescriptorsV3(); !ok {
			return circuitPartDescriptor
		}
	}
	if l == nil {
		return circuitPartPolicy
	}
	return ""
}
