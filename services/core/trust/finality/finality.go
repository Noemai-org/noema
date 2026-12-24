// Package finality is the decision table of Trust over the effect-state lattice, finality and the per-tenant exposure meter (TRU-17 slice 1; REQ-TRU-014, INV-32, INV-31, INV-20; A893, A912).
//
// Implements REQ-TRU-014 (the table; the meter's database row, its update in the spend transaction and the CONFIRM with the packet are later slices).
//
// May import: the standard library, trust/lattice.
//
// Must never: read a clock (the caller passes the dates it holds; there is no "now"), name a pack classification, hold a window, an envelope or a threshold (they are Founder data in the pack,
// AGENT-16, FD-18), cache the meter, treat elapsed time as finality, or return a number out of the reserved magnitude that would take the meter past its limit.
package finality

import (
	"time"

	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

// ReasonFinalityNotEstablished is the reason code of an absence that cannot be acted on (REQ-TRU-014).
const ReasonFinalityNotEstablished = "FINALITY_NOT_ESTABLISHED"

// Disposition is what the table says. It is not yet a decision outcome: the caller maps it, and applies the policy and the approval threshold, after.
type Disposition string

// The four dispositions.
const (
	Eligible Disposition = "ELIGIBLE" // a remedy may be asked for
	Wait     Disposition = "WAIT"     // pending, unknown or uncertain: wait with a watch
	Escalate Disposition = "ESCALATE" // a person decides
	Reject   Disposition = "REJECT"   // the effect is confirmed or a correction already exists
)

// Magnitude is a bounded integer in a unit the pack declares (A1069, D3; M1, M3). A currency's minor unit is one kind of unit; items, hours and seats are others. The core never assumes a
// unit is money: it compares units for equality and nothing else.
type Magnitude struct {
	Value int64
	Unit  string
}

// Meter is the tenant's exposure meter for one unit, as read in the spend transaction, never cached (it is keyed by tenant and unit). Declared is true when the pack declares an envelope for the tenant (the table reads the declaration,
// never a number of its own); with none declared the meter is not consulted. Readable is false when a declared envelope's row could not be read.
type Meter struct {
	Declared bool
	Readable bool
	Unit     string
	Used     int64
	Limit    int64
}

// Input is everything the table reads. EffectAt is the instant the original effect was attempted, where the declared window starts. ReadAt is the date of the authoritative read that recorded
// the absence (A912: the read proves finality, not the clock). There is no "now": a time that passes changes no answer (SYNTHETIC dates in the POC).
type Input struct {
	Declaration lattice.Declaration
	EffectAt    time.Time
	ReadAt      time.Time
	Remedy      Magnitude
	Meter       Meter
}

// Result is the table's answer. Reserve is the magnitude the spend transaction must add to the meter; it is non-zero only where the pack declares an envelope and an eligible remedy fits it (A893: every remedy reserves, whatever its finality).
type Result struct {
	Disposition Disposition
	Reason      string // ReasonFinalityNotEstablished, or empty (the other reason codes are the caller's, §32.2)
	Watch       bool   // wait with a watch and a deadline
	Contain     bool   // contain the target
	Reserve     int64  // in the unit of the meter and of the remedy
}

// Decide applies the table. It fails closed: a state it does not know escalates, and nothing else is eligible than a confirmed absence.
func Decide(in Input) Result {
	switch in.Declaration.State {
	case lattice.Contradictory:
		return Result{Disposition: Escalate, Contain: true}
	case lattice.EffectPending, lattice.CorrectionPending, lattice.EffectUnknown, lattice.OrderUncertain, lattice.InsufficientEvidence:
		return Result{Disposition: Wait, Watch: true}
	case lattice.EffectConfirmed, lattice.CorrectionConfirmed:
		return Result{Disposition: Reject}
	case lattice.EffectAbsentConfirmed:
		return absence(in)
	default:
		return Result{Disposition: Escalate}
	}
}

// absence decides a confirmed absence, on two grounds (A912), both requiring the absence: (a) final absence, (b) room on a declared envelope. Where an envelope is declared every eligible remedy
// reserves and one that does not fit escalates, whatever its finality (A893); where none is declared only (a) allows.
func absence(in Input) Result {
	notEstablished := Result{Disposition: Escalate, Reason: ReasonFinalityNotEstablished}
	final, kindDeclared := false, true
	switch in.Declaration.Finality.Kind {
	case lattice.Irrevocable:
		final = true
	case lattice.RevocableWithin:
		w := in.Declaration.Finality.WindowSeconds
		if w <= 0 {
			return notEstablished
		}
		// the read is dated after the window closed: not at the close, not before the effect, not undated
		final = !in.EffectAt.IsZero() && !in.ReadAt.IsZero() && in.ReadAt.After(in.EffectAt.Add(time.Duration(w)*time.Second))
	default:
		kindDeclared = false // an undeclared finality is not eligible, with or without room
	}
	if !kindDeclared {
		return notEstablished
	}
	if !in.Meter.Declared {
		if final {
			return Result{Disposition: Eligible}
		}
		return notEstablished
	}
	r, m := in.Remedy, in.Meter
	if m.Readable && m.Unit != "" && m.Unit == r.Unit && r.Value > 0 && m.Used >= 0 && m.Limit >= 0 && r.Value <= m.Limit-m.Used {
		return Result{Disposition: Eligible, Reserve: r.Value}
	}
	if final {
		return Result{Disposition: Escalate} // absence is final but the declared envelope has no room: a person decides; the reason code is the caller's
	}
	return notEstablished
}
