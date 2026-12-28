package main

import (
	"context"
	"errors"
	"strings"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// compose_governed.go is the adapter of the governed-write gate (GW1, A1320; REQ-TRU-014, INV-31, INV-32, INV-20, AGENT-16): it holds a pack's effect-state lattice and governed limits, both read from
// the pack's verified limits files, and the tenant's exposure meter, and answers Trust's one question with the finality table (trust/finality). It holds no number of its own (INV-14): the
// reason codes, the unit, the envelope and the approval threshold are the pack's. A capability the pack does not govern, or governs as a containment or a guarded update, is not finality-gated.

// ErrGovernedGate is every refusal to build the adapter or to answer: the pack's files are not exactly right, or the meter cannot be read. The caller fails closed.
var ErrGovernedGate = errors.New("cmd/core: the governed-write gate cannot answer")

// ExposureReader reads the tenant's meter for one unit inside the tenant's own login (exposure_read): never cached. Declared is false when no envelope row exists.
type ExposureReader interface {
	Read(ctx context.Context, tenantID, unit string) (used, limit int64, declared bool, err error)
}

// SlotHolds answers whether the effect slot of an action already holds an earlier dispatch whose outcome is not resolved (RCV-06, A1437): the Execution side's read-only slot view
// (executionSide.Slots), over the tenant's own execution login. It writes nothing.
type SlotHolds interface {
	Unresolved(ctx context.Context, tenantID, slotKey string) (bool, error)
}

// governedGate is one pack's gate.
type governedGate struct {
	pack     *trustpack.Pack
	table    lattice.Table
	rows     map[string]string // the core's name of a classification -> its name in the pack's table (A1067, A2125)
	limits   finality.GovernedLimits
	compens  map[string]bool // capabilities declared COMPENSATING
	exposure ExposureReader
	// families is the slot family of each governed capability (the descriptor's `governed_write.slot_key.family`), and slots the slot view the composition plugs in once the Execution side's
	// logins exist (plugGovernedSlots). With no slot view the gate cannot tell whether an earlier dispatch is unresolved, so it answers nothing and the evaluation fails closed (A1437).
	families map[string]string
	slots    SlotHolds
	// report says which branch of Evaluate answered, as a name from a fixed vocabulary and never a value (A1401, AGENT-13). Nil says nothing. It changes no answer.
	report func(branch, held string)
}

var _ intake.Governed = (*governedGate)(nil)

// newGovernedGate reads the pack's lattice and its governed limits from the verified limits files the pack kept: exactly one file must load as each. A pack that declares no governed capability
// returns nil and no error (nothing to gate). Governed capabilities with no lattice, no limits or no reason codes are an error: the gate is never silently absent.
func newGovernedGate(p *trustpack.Pack, meter ExposureReader) (*governedGate, error) {
	descriptors, ok := p.DescriptorsV3()
	if !ok || len(p.GovernedCapabilities()) == 0 {
		return nil, nil
	}
	compens := map[string]bool{}
	for _, d := range descriptors {
		if d.GovernedWrite != nil && d.GovernedWrite.Archetype == "COMPENSATING" {
			compens[string(d.CapabilityId)] = true
		}
	}
	if len(compens) == 0 {
		return nil, nil
	}
	if meter == nil {
		return nil, ErrGovernedGate
	}
	var table lattice.Table
	var limits finality.GovernedLimits
	tables, sets := 0, 0
	for _, raw := range p.LimitsFiles() {
		if t, err := lattice.Load(raw); err == nil {
			table, tables = t, tables+1
			continue
		}
		if g, err := finality.ParseLimits(raw); err == nil {
			limits, sets = g, sets+1
		}
	}
	r := table.Reasons()
	if tables != 1 || sets != 1 || r.Reject == "" || r.NotEstablished == "" || r.EnvelopeFull == "" {
		return nil, ErrGovernedGate
	}
	rows, ok := rowsByCoreName(table)
	if !ok {
		return nil, ErrGovernedGate
	}
	families, err := slotFamilies(p.PackBytes())
	if err != nil {
		return nil, ErrGovernedGate
	}
	return &governedGate{pack: p, table: table, rows: rows, limits: limits, compens: compens, exposure: meter, families: families}, nil
}

// declared is what the pack says of a classification, and of the finality its original states.
func (g *governedGate) declared(classification, stated string) lattice.Declaration {
	if row, ok := g.rows[classification]; ok {
		classification = row
	}
	return g.table.LookupStated(classification, stated)
}

// rowsByCoreName is the name each row has in the pack's table, by the core's name of it. A1067 renamed four classifications and left them as they are in pack data. A row the core has no name for is never asked for.
// Two rows of one name are refused.
func rowsByCoreName(t lattice.Table) (map[string]string, bool) {
	rows := map[string]string{}
	for _, row := range t.Names() {
		c, known := reconcile.ParseClassification(row)
		if !known {
			continue
		}
		if _, twice := rows[string(c)]; twice {
			return nil, false
		}
		rows[string(c)] = row
	}
	return rows, true
}

// Evaluate answers the question. The remedy's magnitude is the plan step's, in the unit of the pack's limits; any other unit, no magnitude or a classification the table does not know
// escalates (the table's own default).
func (g *governedGate) Evaluate(ctx context.Context, q intake.GovernedQuery) (intake.GovernedAnswer, error) {
	if g == nil || !g.compens[q.CapabilityID] {
		return intake.GovernedAnswer{}, nil
	}
	reasons := g.table.Reasons()
	say := func(branch string) {
		if g.report != nil {
			g.report(branch, "sealed_original="+presence(q.Original != nil)+" sealed_original_ref="+presence(q.Original != nil && q.Original.Ref != nil)+" step_magnitude="+presence(q.Step.Magnitude != nil))
		}
	}
	escalate := func(branch, code string) (intake.GovernedAnswer, error) {
		say(branch)
		return intake.GovernedAnswer{Governed: true, Disposition: finality.Escalate, ReasonCode: code}, nil
	}
	m := q.Step.Magnitude
	if m == nil || m.Value < 1 || m.Unit != g.limits.Limits.Unit {
		switch {
		case m == nil:
			return escalate("no_step_magnitude", reasons.NotEstablished)
		case m.Value < 1:
			return escalate("step_magnitude_below_one", reasons.NotEstablished)
		}
		return escalate("step_unit_not_the_limits_unit", reasons.NotEstablished)
	}
	if o, declared := g.table.Original(); !declared || o.Watch == nil || q.Original == nil || q.Original.Ref == nil {
		return escalate("no_original_ref_or_watch", reasons.NotEstablished) // no declared original write to watch: a remedy cannot be allowed (A1338, fail closed)
	}
	// A1437: an earlier dispatch of this action whose outcome is not resolved (its slot is still held with no finding of absence) means the absence the table needs is not established. No new
	// write is allowed for it: a person decides, by the existing branch and with the pack's existing code. A slot that cannot be read fails closed.
	held, err := g.slotHeld(ctx, q)
	if err != nil {
		say("slot_unreadable")
		return intake.GovernedAnswer{}, ErrGovernedGate
	}
	if held {
		return escalate("earlier_dispatch_unresolved", reasons.NotEstablished)
	}
	remedy := finality.Magnitude{Value: m.Value, Unit: m.Unit}
	adm, err := finality.Admit(g.limits.Limits, finality.Usage{}, remedy)
	if err != nil || !adm.Allowed {
		return escalate("envelope_not_admitted", reasons.EnvelopeFull)
	}
	used, limit, declared, err := g.exposure.Read(ctx, q.TenantID, m.Unit)
	if err != nil {
		say("meter_unreadable")
		return intake.GovernedAnswer{}, ErrGovernedGate
	}
	declaration := g.declared(q.Classification, q.Original.Ref.Finality) // the original's own statement of its finality; empty or unknown is UNDECLARED (A1353)
	res := finality.Decide(finality.Input{
		Declaration: declaration,
		Remedy:      remedy,
		Meter:       finality.Meter{Declared: declared, Readable: true, Unit: m.Unit, Used: used, Limit: limit},
	})
	ans := intake.GovernedAnswer{Governed: true, Disposition: res.Disposition, Unit: m.Unit, Reserve: res.Reserve, Confirm: res.Disposition == finality.Eligible && adm.Confirm}
	switch {
	case res.Disposition == finality.Reject:
		ans.ReasonCode = reasons.Reject
	case res.Disposition == finality.Eligible:
	case res.Reason == finality.ReasonFinalityNotEstablished:
		ans.ReasonCode = reasons.NotEstablished
	case res.Disposition == finality.Escalate && declared && declaration.State == lattice.EffectAbsentConfirmed:
		ans.ReasonCode = reasons.EnvelopeFull
	default:
		ans.ReasonCode = reasons.NotEstablished
	}
	switch {
	case res.Disposition == finality.Reject:
		say("decided:reject")
	case res.Disposition == finality.Eligible:
		say("decided:eligible")
	case q.Original.Ref.Finality == "":
		say("decided:stated_finality_empty")
	default:
		say("decided:" + strings.ToLower(string(res.Disposition)))
	}
	return ans, nil
}

// slotHeld derives the step's slot key as the grant would (platform/slotkey: the capability's family and the step's evidence-resolved target) and asks the slot view. A governed capability with no
// family, a target that forms no key, or no slot view is an error: the gate never guesses that a slot is free.
func (g *governedGate) slotHeld(ctx context.Context, q intake.GovernedQuery) (bool, error) {
	family, ok := g.families[q.CapabilityID]
	if !ok || g.slots == nil {
		return false, ErrGovernedGate
	}
	key, err := slotkey.Derive(family, q.Step.TargetRef)
	if err != nil {
		return false, ErrGovernedGate
	}
	return g.slots.Unresolved(ctx, q.TenantID, key)
}

// plugGovernedSlots gives the governed-write gate of a Trust service its slot view over the Execution side's per-tenant views, once they exist (A1437), each read bounded by the gate's own
// read timeout (the one its exposure reader has). A service with no governed gate, or no views, plugs nothing, and a governed write then fails closed at the gate.
func plugGovernedSlots(svc *intake.Service, views map[string]slotReader) {
	if svc == nil || len(views) == 0 {
		return
	}
	if g, ok := svc.Governed.(*governedGate); ok && g != nil {
		if r, ok := g.exposure.(poolExposureReader); ok && r.Timeout > 0 {
			g.slots = tenantSlots{views: views, timeout: r.Timeout}
		}
	}
}

// tenantSlots is SlotHolds over one view per tenant. A tenant with no view is an error, never another tenant's answer (INV-12).
type tenantSlots struct {
	views   map[string]slotReader
	timeout time.Duration
}

func (t tenantSlots) Unresolved(ctx context.Context, tenantID, slotKey string) (bool, error) {
	v, ok := t.views[tenantID]
	if !ok || v == nil {
		return false, ErrGovernedGate
	}
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	return v.SlotUnresolved(ctx, tenantID, slotKey)
}

// packMagnitudes is trustport.Magnitudes over a pack: the parameter is the one the capability's descriptor names as its magnitude bound, the unit is the one of the pack's governed limits. A capability
// that declares no bound, or a pack whose limits do not load, names none.
type packMagnitudes struct {
	params map[string]string
	unit   string
}

var _ trustport.Magnitudes = packMagnitudes{}

func (m packMagnitudes) MagnitudeOf(capabilityID string) (string, string, bool) {
	param, ok := m.params[capabilityID]
	return param, m.unit, ok && m.unit != ""
}

// newPackMagnitudes reads the bounds from the pack's descriptors and the unit from its governed limits; a pack with no bound gives nil.
func newPackMagnitudes(p *trustpack.Pack) trustport.Magnitudes {
	descriptors, ok := p.DescriptorsV3()
	if !ok {
		return nil
	}
	params := map[string]string{}
	for _, d := range descriptors {
		if d.GovernedWrite != nil && d.GovernedWrite.MagnitudeBound != nil {
			params[string(d.CapabilityId)] = string(d.GovernedWrite.MagnitudeBound.Parameter)
		}
	}
	if len(params) == 0 {
		return nil
	}
	for _, raw := range p.LimitsFiles() {
		if g, err := finality.ParseLimits(raw); err == nil {
			return packMagnitudes{params: params, unit: g.Limits.Unit}
		}
	}
	return nil
}

// presence is the word a diagnostic line uses for whether a thing is there (A1401): never its value.
func presence(there bool) string {
	if there {
		return "present"
	}
	return "absent"
}
