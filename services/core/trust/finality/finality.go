// Package finality is the decision table of Trust over the effect-state lattice, finality and the per-tenant exposure meter (TRU-17 slice 1; REQ-TRU-014, INV-32, INV-31, INV-20).
//
// Implements REQ-TRU-014 (the table; the meter's database row, its update in the spend transaction and the CONFIRM with the packet are later slices).
//
// May import: the standard library, trust/lattice.
//
// Must never: read a clock (the caller passes both times), name a pack classification, hold a window, an envelope or a threshold (they are Founder data in the pack, AGENT-16, FD-18), cache the
// meter, treat elapsed time as finality, or return a number out of the reserved amount that would take the meter past its limit.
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

// Amount is a remedy's amount: integer minor units and a currency (M1, M3).
type Amount struct {
	Minor    int64
	Currency string
}

// Meter is the tenant's exposure meter as read in the spend transaction, never cached. Readable is false when the row could not be read.
type Meter struct {
	Readable bool
	Currency string
	Used     int64
	Limit    int64
}

// Input is everything the table reads. ConfirmedAt is when the absence was confirmed; Now is the caller's clock (SYNTHETIC in the POC).
type Input struct {
	Declaration lattice.Declaration
	ConfirmedAt time.Time
	Now         time.Time
	Remedy      Amount
	Meter       Meter
}

// Result is the table's answer. Reserve is the amount the spend transaction must add to the meter; it is non-zero only for an eligible revocable remedy.
type Result struct {
	Disposition Disposition
	Reason      string // ReasonFinalityNotEstablished, or empty (the other reason codes are the caller's, §32.2)
	Watch       bool   // wait with a watch and a deadline
	Contain     bool   // contain the target
	Reserve     int64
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

func absence(in Input) Result {
	notEstablished := Result{Disposition: Escalate, Reason: ReasonFinalityNotEstablished}
	switch in.Declaration.Finality.Kind {
	case lattice.Irrevocable:
		return Result{Disposition: Eligible}
	case lattice.RevocableWithin:
		w := in.Declaration.Finality.WindowSeconds
		if w <= 0 || in.ConfirmedAt.IsZero() || !in.Now.After(in.ConfirmedAt.Add(time.Duration(w)*time.Second)) {
			return notEstablished
		}
		r, m := in.Remedy, in.Meter
		if !m.Readable || m.Currency == "" || m.Currency != r.Currency || r.Minor <= 0 || m.Used < 0 || m.Limit < 0 || r.Minor > m.Limit-m.Used {
			return notEstablished
		}
		return Result{Disposition: Eligible, Reserve: r.Minor}
	default:
		return notEstablished
	}
}
