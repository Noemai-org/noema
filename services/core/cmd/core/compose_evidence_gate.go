package main

// compose_evidence_gate.go keeps the enterprise unread for a request Trust will refuse at T4 or T5 (UND-07; REQ-INT-005, REQ-CAP-002; INV-18, BD-08; US-10, US-22, PUS-03). The runner reads the evidence
// before it asks Trust, because T9 needs the snapshot. For a prohibited or unknown capability and for an intent the pack does not cover, that read would look at a target for a request that must
// be refused first; and an intent with no target cannot be read at all, so the turn ended in an error and no decision was recorded.
//
// The gate decides nothing. It asks the same two ports with the same stored intent as T4 and T5, and when either would refuse it answers with no snapshot. Trust then makes and records the refusal.
// If Trust did not refuse after all, T9 has nothing to decide on and ends UNKNOWN: no snapshot is never read as a good one (INV-19).

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// evidenceGate is the Evidence port in front of the process's own reads, over the ports Trust itself is built with.
type evidenceGate struct {
	Intents      intake.Intents
	Capabilities intake.Capabilities
	Scope        intake.Scope
	base         orchestrator.Evidence
}

var _ orchestrator.Evidence = evidenceGate{}

// errGatePort is a gate that lost one of the ports it asks: it cannot tell what Trust would refuse, so nothing is read.
var errGatePort = errors.New("cmd/core: the evidence gate lacks a port of Trust")

// before puts the gate in front of base. With no base, or with none of the three ports (Trust is not built, so nothing is decided), it returns base. A gate that lost only some of them stays in front and reads nothing.
func (g evidenceGate) before(base orchestrator.Evidence) orchestrator.Evidence {
	if isNilValue(base) || isNilValue(g.Intents) && isNilValue(g.Capabilities) && isNilValue(g.Scope) {
		return base
	}
	g.base = base
	return g
}

// Read answers no snapshot for a request that T4 or T5 refuses, and the base's answer for every other. A reference the base would refuse, and another principal's intent, are left to the base, whose
// refusal tells the caller nothing (INV-12). A missing port, a port that cannot answer and a session with no tenant or no principal are errors, and nothing is read.
func (g evidenceGate) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	if isNilValue(g.Intents) || isNilValue(g.Capabilities) || isNilValue(g.Scope) {
		return orchestrator.EvidenceRef{}, errGatePort
	}
	if s.TenantID == "" || s.PrincipalID == "" {
		return orchestrator.EvidenceRef{}, orchestrator.ErrNoSession
	}
	id, version, err := contracts.ParseIntentRef(intentRef)
	if err != nil {
		return g.base.Read(ctx, s, intentRef)
	}
	intent, err := g.Intents.Get(ctx, s.TenantID, id, version)
	if err != nil {
		return orchestrator.EvidenceRef{}, fmt.Errorf("cmd/core: the intent before its evidence: %w", err)
	}
	if intent.PrincipalID != s.PrincipalID {
		return g.base.Read(ctx, s, intentRef)
	}
	c, asked, err := g.Capabilities.Requested(ctx, intent)
	if err != nil {
		return orchestrator.EvidenceRef{}, fmt.Errorf("cmd/core: the requested capability before the evidence: %w", err)
	}
	if asked && (!c.Registered || c.Prohibited) {
		return orchestrator.EvidenceRef{}, nil
	}
	covered, err := g.Scope.InScope(ctx, s.TenantID, intent.IntentNode)
	if err != nil {
		return orchestrator.EvidenceRef{}, fmt.Errorf("cmd/core: the scope before the evidence: %w", err)
	}
	if !covered {
		return orchestrator.EvidenceRef{}, nil
	}
	return g.base.Read(ctx, s, intentRef)
}
