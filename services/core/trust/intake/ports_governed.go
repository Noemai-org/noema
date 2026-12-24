package intake

import (
	"context"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

// The port of the governed-write gate (GW1, A1320; REQ-TRU-014, INV-32, INV-31, INV-20). It is defined here, by its consumer, so Trust imports no adapter (INV-01, SoT 51); the composition root
// supplies the adapter, which holds the pack's effect-state lattice, the pack's limits and the exposure meter. The port answers with data. It never builds a decision: Trust does.

// PlanMagnitude is the bounded integer a plan step moves, in the unit the pack declares (A1069): the value of the parameter its capability's descriptor names as the magnitude bound.
type PlanMagnitude struct {
	Value int64
	Unit  string
	// Ref names the sealed original's write where the pack's lattice declares where to read it (A1338): the key, correlation, capability and target reference the post-remedy watch's first read needs.
	// nil when the pack declares none; a remedy is then not allowed (fail closed).
	Ref *OriginalRef
}

// OriginalRef is the original write of a remedy, as the sealed original names it (A1338; outcome/postremedy FirstRead).
type OriginalRef struct {
	Key           string
	CorrelationID string
	Capability    string
	TargetRef     string
	// Finality is the finality the sealed original states, as the pack's declaration names its member (A1353); empty when the original states none, which the gate reads as UNDECLARED.
	Finality string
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
	// Original is the sealed original T10 kept, with the write it names where the pack declares it (A1338); nil when the reconciliation gave none.
	Original *PlanMagnitude
	Now      int64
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

// The plan facts that carry the sealed original's write (A1338), as text, beside the magnitude. They are stored with the decision's plan inputs (immutable) and are the post-remedy watch's only source.
const (
	OriginalKeyFact         = "original_key"
	OriginalCorrelationFact = "original_correlation"
	OriginalCapabilityFact  = "original_capability"
	OriginalTargetRefFact   = "original_target_ref"
)

// WithOriginalMagnitude adds the fact to a copy of the facts, and removes any value of the same name that came from elsewhere. A nil magnitude, or one under one, adds nothing, so a param that
// names the fact is not plannable (fail closed).
func WithOriginalMagnitude(in map[string]string, m *PlanMagnitude) map[string]string {
	out := cloneStrings(in)
	if out == nil {
		out = map[string]string{}
	}
	for _, name := range []string{OriginalMagnitudeFact, OriginalKeyFact, OriginalCorrelationFact, OriginalCapabilityFact, OriginalTargetRefFact} {
		delete(out, name)
	}
	if m != nil && m.Value >= 1 {
		out[OriginalMagnitudeFact] = strconv.Itoa(int(m.Value))
		if r := m.Ref; r != nil && r.Key != "" && r.CorrelationID != "" && r.Capability != "" && r.TargetRef != "" {
			out[OriginalKeyFact], out[OriginalCorrelationFact], out[OriginalCapabilityFact], out[OriginalTargetRefFact] = r.Key, r.CorrelationID, r.Capability, r.TargetRef
		}
	}
	return out
}

// sealedFactReserved is the prefix of the facts of the sealed original (WithOriginalMagnitude); a sealed fact never takes one of those names.
const sealedFactReserved = "original_"

// WithSealedFacts adds the facts the pack declares from sealed evidence (GW1, A1377, N3) to a copy of the facts: a value of the same name that came from a step or the intent is replaced, so the
// sealed evidence is the only source of a fact it names. A name of the sealed original's facts is never taken. No sealed facts adds nothing, so a param that names one is not plannable (fail closed).
func WithSealedFacts(in, sealed map[string]string) map[string]string {
	out := cloneStrings(in)
	if out == nil {
		out = map[string]string{}
	}
	for name, v := range sealed {
		if strings.HasPrefix(name, sealedFactReserved) {
			continue
		}
		out[name] = v
	}
	return out
}

// factSetOf is a copy of the facts as a FactSet; nil for none.
func factSetOf(m map[string]string) *FactSet {
	if len(m) == 0 {
		return nil
	}
	return &FactSet{Facts: cloneStrings(m)}
}

func paramSetOf(m map[string]map[string]string) *ParamSet {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(m))
	for id, p := range m {
		out[id] = cloneStrings(p)
	}
	return &ParamSet{ByCapability: out}
}

func capabilitySetOf(ids []string) *CapabilitySet {
	if len(ids) == 0 {
		return nil
	}
	return &CapabilitySet{IDs: append([]string(nil), ids...)}
}

func clonePlanMagnitude(m *PlanMagnitude) *PlanMagnitude {
	if m == nil {
		return nil
	}
	c := *m
	if m.Ref != nil {
		r := *m.Ref
		c.Ref = &r
	}
	return &c
}
