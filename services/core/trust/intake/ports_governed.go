package intake

import (
	"context"
	"strconv"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

// The port of the governed-write gate (GW1, A1320; REQ-TRU-014, INV-32, INV-31, INV-20). It is defined here, by its consumer, so Trust imports no adapter (INV-01, SoT 51); the composition root
// supplies the adapter, which holds the pack's effect-state lattice, the pack's limits and the exposure meter. The port answers with data. It never builds a decision: Trust does.

// PlanMagnitude is the bounded integer a plan step moves, in the unit the pack declares (A1069): the value of the parameter its capability's descriptor names as the magnitude bound.
type PlanMagnitude struct {
	Value int64
	Unit  string
}

// GovernedQuery is one question about the one write step of the plan: which capability, over which sealed evidence and which classification, for whom, and how much.
type GovernedQuery struct {
	TenantID       string
	PrincipalID    string
	IntentID       string
	CapabilityID   string
	SnapshotID     string
	Classification string // the classification T10 derived, as the pack names it
	Step           PlanStep
	Now            int64
}

// GovernedAnswer is what the adapter says. Governed is false for a capability the pack does not govern: nothing else is then read. For a governed one, Disposition is the finality table's
// (finality.Decide), ReasonCode the pack reason code the table's answer maps to (empty for ELIGIBLE), and Reserve the room the decision takes in the exposure meter (zero when none).
type GovernedAnswer struct {
	Governed    bool
	Disposition finality.Disposition
	ReasonCode  string
	Unit        string
	Reserve     int64
	// Confirm is set for an ELIGIBLE write whose magnitude is strictly above the pack's approval threshold (finality.Admit): a person confirms it before any grant (INV-34, REQ-TRU-015).
	Confirm bool
}

// Governed is the finality and exposure gate of a governed write.
type Governed interface {
	Evaluate(ctx context.Context, q GovernedQuery) (GovernedAnswer, error)
}

// RecordReservation is the room a decision takes in the exposure meter, as plain values: the Recorder reserves it in the decision's own transaction (A1130) and the decision fails whole when the
// meter refuses.
type RecordReservation struct {
	Unit      string
	Magnitude int64
}

// OriginalMagnitudeFact is the plan fact that carries the sealed original's magnitude as decimal text (GW1, OD-GW1-AMOUNT). A graph param names it with `fact`; nothing else supplies a remedy's amount.
const OriginalMagnitudeFact = "original_magnitude"

// WithOriginalMagnitude adds the fact to a copy of the facts, and removes any value of the same name that came from elsewhere. A nil magnitude, or one under one, adds nothing, so a param that
// names the fact is not plannable (fail closed).
func WithOriginalMagnitude(in map[string]string, m *PlanMagnitude) map[string]string {
	out := cloneStrings(in)
	if out == nil {
		out = map[string]string{}
	}
	delete(out, OriginalMagnitudeFact)
	if m != nil && m.Value >= 1 {
		out[OriginalMagnitudeFact] = strconv.Itoa(int(m.Value))
	}
	return out
}

func clonePlanMagnitude(m *PlanMagnitude) *PlanMagnitude {
	if m == nil {
		return nil
	}
	c := *m
	return &c
}
