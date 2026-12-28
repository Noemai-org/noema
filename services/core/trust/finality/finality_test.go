package finality_test

// TRU-17 slice 1 (N1, REQ-TRU-014; INV-32, INV-31, INV-20): the decision table over the effect-state lattice, finality and the exposure meter. SYNTHETIC values only (AGENT-25): every
// window, envelope and amount below is a test value, never a Founder value (AGENT-16, FD-18).
//
// The table, from REQ-TRU-014, as A893 and A912 read it: a contradiction escalates and contains; pending, unknown and uncertain states wait with a watch; a confirmed original effect or an
// existing correction is rejected; a confirmed absence is eligible on one of two grounds. (a) FINAL ABSENCE: the source declares IRREVOCABLE, or it declares REVOCABLE_WITHIN and the
// authoritative read is itself dated after the declared window closed; the read proves finality, never the clock (the table reads no clock). (b) ENVELOPE ROOM: the pack declares an envelope and
// the remedy fits on the per-tenant meter, and the reservation is written in the same spend transaction. Where the pack declares an envelope every eligible remedy reserves, whatever its
// finality, and a remedy that does not fit escalates; where it declares none, only (a) can allow. Absence is required on both. Otherwise ESCALATE FINALITY_NOT_ESTABLISHED.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

var t0 = time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)

func irrevocable(s lattice.State) lattice.Declaration {
	return lattice.Declaration{State: s, Terminal: true, Finality: lattice.Finality{Kind: lattice.Irrevocable}}
}

func revocable(s lattice.State, window int64) lattice.Declaration {
	return lattice.Declaration{State: s, Terminal: true, Finality: lattice.Finality{Kind: lattice.RevocableWithin, WindowSeconds: window}}
}

// roomyMeter is an envelope the pack declares, with room (900 free).
func roomyMeter() finality.Meter {
	return finality.Meter{Declared: true, Readable: true, Unit: "UAA", Used: 100, Limit: 1000}
}

// noEnvelope is a pack that declares none: the meter is not consulted.
func noEnvelope() finality.Meter { return finality.Meter{} }

// in is a read taken 48 hours after the original effect, long after any window the tests declare, against a roomy envelope.
func in(d lattice.Declaration) finality.Input {
	return finality.Input{Declaration: d, EffectAt: t0, ReadAt: t0.Add(48 * time.Hour), Remedy: finality.Magnitude{Value: 200, Unit: "UAA"}, Meter: roomyMeter()}
}

// REQ-TRU-014: the states that wait, wait with a watch, and never act.
func TestPendingUnknownAndUncertainStatesWaitWithAWatch(t *testing.T) {
	for _, s := range []lattice.State{lattice.EffectPending, lattice.CorrectionPending, lattice.EffectUnknown, lattice.OrderUncertain, lattice.InsufficientEvidence} {
		t.Run(string(s), func(t *testing.T) {
			r := finality.Decide(in(irrevocable(s)))
			if r.Disposition != finality.Wait || !r.Watch || r.Contain || r.Reserve != 0 {
				t.Fatalf("Decide = %+v, want WAIT with a watch, no containment and nothing reserved", r)
			}
		})
	}
}

func TestAContradictionEscalatesAndContains(t *testing.T) {
	r := finality.Decide(in(irrevocable(lattice.Contradictory)))
	if r.Disposition != finality.Escalate || !r.Contain || r.Reserve != 0 {
		t.Fatalf("Decide = %+v, want ESCALATE with containment", r)
	}
}

// REQ-TRU-014: a confirmed original effect, or a correction that already exists, is rejected, whatever the finality and the meter say.
func TestAConfirmedEffectOrAnExistingCorrectionIsRejected(t *testing.T) {
	for _, s := range []lattice.State{lattice.EffectConfirmed, lattice.CorrectionConfirmed} {
		for _, d := range []lattice.Declaration{irrevocable(s), revocable(s, 60), {State: s, Finality: lattice.Finality{Kind: lattice.Undeclared}}} {
			if r := finality.Decide(in(d)); r.Disposition != finality.Reject || r.Reserve != 0 {
				t.Fatalf("Decide(%s, %s) = %+v, want REJECT", s, d.Finality.Kind, r)
			}
		}
	}
}

// INV-32, A912 (a): a confirmed absence with declared irrevocable finality is eligible when the pack declares no envelope, and reserves nothing (FINALITY-01).
func TestAConfirmedAbsenceWithIrrevocableFinalityAndNoEnvelopeIsEligibleAndReservesNothing(t *testing.T) {
	x := in(irrevocable(lattice.EffectAbsentConfirmed))
	x.Meter = noEnvelope()
	x.ReadAt, x.EffectAt = time.Time{}, time.Time{} // an irrevocable effect needs no date
	r := finality.Decide(x)
	if r.Disposition != finality.Eligible || r.Reserve != 0 || r.Reason != "" {
		t.Fatalf("Decide = %+v, want ELIGIBLE with nothing reserved", r)
	}
}

// A893: every remedy reserves where the pack declares an envelope, whatever its finality (SR's P1 on noema#1184). An irrevocable remedy takes room on the meter.
func TestAnIrrevocableRemedyReservesWhereTheEnvelopeIsDeclared(t *testing.T) {
	r := finality.Decide(in(irrevocable(lattice.EffectAbsentConfirmed)))
	if r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide = %+v, want ELIGIBLE reserving 200", r)
	}
}

// A893: a full envelope means ESCALATE, irrevocable included, and an unreadable or mismatched one is not room either; nothing is reserved and nothing is dispatched.
func TestAnIrrevocableRemedyThatDoesNotFitTheDeclaredEnvelopeEscalates(t *testing.T) {
	for name, m := range map[string]finality.Meter{
		"full":         {Declared: true, Readable: true, Unit: "UAA", Used: 900, Limit: 1000},
		"one over":     {Declared: true, Readable: true, Unit: "UAA", Used: 801, Limit: 1000},
		"unreadable":   {Declared: true, Readable: false, Unit: "UAA", Used: 0, Limit: 1000},
		"another unit": {Declared: true, Readable: true, Unit: "USD", Used: 0, Limit: 1000},
	} {
		t.Run(name, func(t *testing.T) {
			x := in(irrevocable(lattice.EffectAbsentConfirmed))
			x.Meter = m
			if r := finality.Decide(x); r.Disposition != finality.Escalate || r.Reserve != 0 {
				t.Fatalf("Decide = %+v, want ESCALATE and nothing reserved", r)
			}
		})
	}
}

// INV-32: elapsed time alone is never finality. The table reads no clock: a revocable effect whose window has long passed is not final unless the authoritative read itself is dated after the
// window closed (A912 (a)). Here the read was taken inside the window; with no envelope declared it is not eligible, however long ago that was.
func TestElapsedTimeAloneIsNeverFinality(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.Meter = noEnvelope()
	x.ReadAt = t0.Add(10 * time.Second) // read inside the window; any later "now" is not an input
	assertNotEstablished(t, finality.Decide(x))
}

// An undeclared finality is not eligible (fail closed), even with room on a declared envelope: nothing says the absence can be acted on (the safer reading; no ruling says otherwise).
func TestAnUndeclaredFinalityIsNotEligible(t *testing.T) {
	assertNotEstablished(t, finality.Decide(in(lattice.Declaration{State: lattice.EffectAbsentConfirmed, Finality: lattice.Finality{Kind: lattice.Undeclared}})))
}

// assertEscalatesWithoutReserving is the answer when absence is final but the declared envelope has no room for the remedy (A893): ESCALATE, nothing reserved, nothing dispatched. The reason
// code is the caller's, so none is asserted.
func assertEscalatesWithoutReserving(t *testing.T, r finality.Result) {
	t.Helper()
	if r.Disposition != finality.Escalate || r.Reserve != 0 || r.Reason == finality.ReasonFinalityNotEstablished {
		t.Fatalf("Decide = %+v, want ESCALATE, nothing reserved, and not %s (absence is final; only the envelope has no room)", r, finality.ReasonFinalityNotEstablished)
	}
}

func assertNotEstablished(t *testing.T, r finality.Result) {
	t.Helper()
	if r.Disposition != finality.Escalate || r.Reason != finality.ReasonFinalityNotEstablished || r.Reserve != 0 {
		t.Fatalf("Decide = %+v, want ESCALATE %s and nothing reserved", r, finality.ReasonFinalityNotEstablished)
	}
}

// A912 (a): a read dated after the declared window closed is final absence, and with no envelope declared it is eligible and reserves nothing.
func TestARevocableEffectIsFinalWhenTheReadIsDatedAfterTheWindowClosed(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.Meter = noEnvelope()
	x.ReadAt = t0.Add(3601 * time.Second)
	if r := finality.Decide(x); r.Disposition != finality.Eligible || r.Reserve != 0 {
		t.Fatalf("Decide = %+v, want ELIGIBLE (ground a) reserving nothing", r)
	}
}

// A912 (a): the read must be dated after the close, not at it and not before it. With no envelope there is no ground (b), so these escalate.
func TestTheReadMustBeDatedAfterTheWindowNotAtItOrBeforeIt(t *testing.T) {
	for name, at := range map[string]time.Time{"at the close": t0.Add(3600 * time.Second), "inside": t0.Add(10 * time.Second), "before the effect": t0.Add(-time.Hour), "undated": {}} {
		t.Run(name, func(t *testing.T) {
			x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
			x.Meter = noEnvelope()
			x.ReadAt = at
			assertNotEstablished(t, finality.Decide(x))
		})
	}
	y := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	y.Meter = noEnvelope()
	y.EffectAt = time.Time{} // the window has no start
	assertNotEstablished(t, finality.Decide(y))
}

// A912 (b), INV-31: confirmed absence with room on a declared envelope is eligible without final absence, and the remedy is reserved (the reservation is written in the same spend
// transaction). A read inside the window is exactly this case.
func TestAnAbsenceReadInsideTheWindowIsEligibleWithRoomOnTheDeclaredEnvelope(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.ReadAt = t0.Add(10 * time.Second)
	if r := finality.Decide(x); r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide = %+v, want ELIGIBLE (ground b) reserving 200", r)
	}
}

// A912, FINALITY-03: no final absence and a full envelope escalates with FINALITY_NOT_ESTABLISHED and reserves nothing.
func TestAnAbsenceReadInsideTheWindowWithAFullEnvelopeEscalates(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.ReadAt = t0.Add(10 * time.Second)
	x.Meter = finality.Meter{Declared: true, Readable: true, Unit: "UAA", Used: 900, Limit: 1000}
	assertNotEstablished(t, finality.Decide(x))
}

// The envelope's edge: a remedy that exactly fills the room is eligible, one more is not.
func TestARemedyThatExactlyFillsTheEnvelopeIsEligibleAndOneMoreIsNot(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Meter = finality.Meter{Declared: true, Readable: true, Unit: "UAA", Used: 800, Limit: 1000}
	x.Remedy.Value = 200
	if r := finality.Decide(x); r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide = %+v, want ELIGIBLE reserving 200", r)
	}
	x.Remedy.Value = 201
	assertEscalatesWithoutReserving(t, finality.Decide(x))
}

// REQ-TRU-014 failure behaviour: an unreadable meter is not eligible; a meter of another currency, or one already past its limit, is not either.
func TestAnUnreadableOrMismatchedOrOverfullMeterIsNotEligible(t *testing.T) {
	cases := map[string]finality.Meter{
		"unreadable":     {Declared: true, Readable: false, Unit: "UAA", Used: 0, Limit: 1000},
		"another unit":   {Declared: true, Readable: true, Unit: "USD", Used: 0, Limit: 1000},
		"already past":   {Declared: true, Readable: true, Unit: "UAA", Used: 1001, Limit: 1000},
		"no currency":    {Declared: true, Readable: true, Unit: "", Used: 0, Limit: 1000},
		"negative used":  {Declared: true, Readable: true, Unit: "UAA", Used: -1, Limit: 1000},
		"negative limit": {Declared: true, Readable: true, Unit: "UAA", Used: 0, Limit: -5},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			x := in(revocable(lattice.EffectAbsentConfirmed, 60))
			x.Meter = m
			assertEscalatesWithoutReserving(t, finality.Decide(x))
		})
	}
}

// A remedy with no amount, a negative amount or no currency is not a remedy: it reserves nothing and is not eligible through the envelope.
func TestARemedyThatIsNotAnAmountIsNotEligibleThroughTheEnvelope(t *testing.T) {
	for name, a := range map[string]finality.Magnitude{"zero": {Value: 0, Unit: "UAA"}, "negative": {Value: -1, Unit: "UAA"}, "no currency": {Value: 5, Unit: ""}} {
		t.Run(name, func(t *testing.T) {
			x := in(revocable(lattice.EffectAbsentConfirmed, 60))
			x.Remedy = a
			assertEscalatesWithoutReserving(t, finality.Decide(x))
		})
	}
}

// A sum that would overflow cannot slip under the limit.
func TestAnAmountThatWouldOverflowTheMeterIsNotEligible(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Meter = finality.Meter{Declared: true, Readable: true, Unit: "UAA", Used: 9007199254740990, Limit: 9007199254740991}
	x.Remedy.Value = 9007199254740991
	assertEscalatesWithoutReserving(t, finality.Decide(x))
}

// A state the table does not know, or an empty input, escalates and acts on nothing (fail closed).
func TestAnUnknownStateEscalatesAndReservesNothing(t *testing.T) {
	for _, d := range []lattice.Declaration{{}, irrevocable(lattice.State("ELSEWHERE")), irrevocable(lattice.State("effect_absent_confirmed"))} {
		if r := finality.Decide(in(d)); r.Disposition != finality.Escalate || r.Reserve != 0 {
			t.Fatalf("Decide(%q) = %+v, want ESCALATE", d.State, r)
		}
	}
}

// INV-32 and REQ-TRU-014 acceptance, as a property over every state, finality, date, meter and remedy (A893, A912): whatever is eligible is a confirmed absence on ground (a) (irrevocable, or
// a read dated after the declared window closed) or ground (b) (a declared envelope with room); where an envelope is declared every eligible remedy fits and reserves its amount, whatever its
// finality; where none is declared only ground (a) allows and nothing is reserved; a remedy that does not fit a declared envelope is never eligible; the table reads no clock, so no later
// time can change an answer; and Decide is deterministic.
func TestINV32NoRemedyIsEligibleOnElapsedTimeAloneOrBeyondTheEnvelope(t *testing.T) {
	states := lattice.States()
	kinds := []lattice.FinalityKind{lattice.Irrevocable, lattice.RevocableWithin, lattice.Undeclared}
	// Elapsed time alone is never final absence (A912): with no envelope declared, a revocable absence whose read is not dated after the window closed (inside it, at its close, before the effect, or
	// undated, or the effect itself undated) is never eligible. These are fixed, so the property cannot pass by a draw that never reaches them (the m32-elapsed fault survived 1 run in 4 at 100 checks, TST-03).
	const exampleWindow = 3600
	for name, at := range map[string][2]time.Time{
		"read inside the window": {t0, t0.Add(time.Duration(exampleWindow-1) * time.Second)},
		"read at the close":      {t0, t0.Add(time.Duration(exampleWindow) * time.Second)},
		"read before the effect": {t0, t0.Add(-time.Hour)},
		"undated read":           {t0, {}},
		"undated effect":         {{}, t0.Add(48 * time.Hour)},
	} {
		x := in(revocable(lattice.EffectAbsentConfirmed, exampleWindow))
		x.EffectAt, x.ReadAt, x.Meter = at[0], at[1], noEnvelope()
		if r := finality.Decide(x); r.Disposition == finality.Eligible {
			t.Fatalf("%s: a revocable absence with no envelope was eligible without a read dated after the window closed: %+v", name, r)
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		s := states[rapid.IntRange(0, len(states)-1).Draw(rt, "state")]
		if rapid.IntRange(0, 1).Draw(rt, "focus") == 0 {
			s = lattice.EffectAbsentConfirmed // half the draws are the one state that can be eligible
		}
		k := kinds[rapid.IntRange(0, 2).Draw(rt, "kind")]
		window := rapid.Int64Range(1, 100000).Draw(rt, "window")
		x := finality.Input{
			Declaration: lattice.Declaration{State: s, Finality: lattice.Finality{Kind: k, WindowSeconds: window}},
			EffectAt:    t0.Add(time.Duration(rapid.Int64Range(-5, 5).Draw(rt, "at")) * time.Hour),
			ReadAt:      t0.Add(time.Duration(rapid.Int64Range(-100000, 400000).Draw(rt, "read")) * time.Second),
			Remedy:      finality.Magnitude{Value: rapid.Int64Range(-5, 2000).Draw(rt, "remedy"), Unit: rapid.SampledFrom([]string{"UAA", "USD", ""}).Draw(rt, "rc")},
			Meter: finality.Meter{Declared: rapid.Bool().Draw(rt, "declared"), Readable: rapid.Bool().Draw(rt, "readable"), Unit: rapid.SampledFrom([]string{"UAA", "USD", ""}).Draw(rt, "mc"),
				Used: rapid.Int64Range(-5, 2000).Draw(rt, "used"), Limit: rapid.Int64Range(-5, 2000).Draw(rt, "limit")},
		}
		if k != lattice.RevocableWithin {
			x.Declaration.Finality.WindowSeconds = 0
		}
		if rapid.IntRange(0, 9).Draw(rt, "undated") == 0 {
			x.ReadAt = time.Time{}
		}
		r := finality.Decide(x)
		if r != finality.Decide(x) {
			rt.Fatalf("Decide is not deterministic for %+v", x)
		}
		if r.Disposition != finality.Eligible {
			if r.Reserve != 0 {
				rt.Fatalf("%+v reserved %d without being eligible", x, r.Reserve)
			}
			return
		}
		if s != lattice.EffectAbsentConfirmed {
			rt.Fatalf("%+v: %s was eligible", x, s)
		}
		final := k == lattice.Irrevocable ||
			(k == lattice.RevocableWithin && !x.EffectAt.IsZero() && !x.ReadAt.IsZero() && x.ReadAt.After(x.EffectAt.Add(time.Duration(window)*time.Second)))
		m := x.Meter
		fits := m.Declared && m.Readable && m.Unit != "" && m.Unit == x.Remedy.Unit && x.Remedy.Value > 0 && m.Used >= 0 && m.Limit >= 0 && m.Used <= m.Limit && x.Remedy.Value <= m.Limit-m.Used
		switch {
		case k == lattice.Undeclared:
			rt.Fatalf("%+v: an undeclared finality was eligible", x)
		case m.Declared:
			if !fits {
				rt.Fatalf("%+v: eligible beyond a declared envelope", x)
			}
			if r.Reserve != x.Remedy.Value || m.Used+r.Reserve > m.Limit {
				rt.Fatalf("%+v: reserved %d", x, r.Reserve)
			}
		default:
			if !final || r.Reserve != 0 {
				rt.Fatalf("%+v: eligible with no envelope declared and absence not final (reserved %d)", x, r.Reserve)
			}
		}
	})
}

// A revocable declaration with no positive window is no declaration (the lattice loader refuses one; the table refuses it too): it is not eligible.
func TestARevocableDeclarationWithoutAPositiveWindowIsNotEligible(t *testing.T) {
	for _, w := range []int64{0, -1} {
		assertNotEstablished(t, finality.Decide(in(revocable(lattice.EffectAbsentConfirmed, w))))
	}
}

// A1069 (D3), INV-32, REQ-TRU-014: finality and exposure are a bounded magnitude in a pack-declared unit; a currency's minor unit is one kind, items are another. The table's answers are
// the same whatever the unit is, and a meter in one unit is no room for a remedy in another (the meter is keyed by (tenant, unit)). SYNTHETIC unit ids.
func TestTheEnvelopeIsKeyedByTheUnitNotByMoney(t *testing.T) {
	const items, hours = "tst.unit.items", "tst.unit.hours"
	x := in(irrevocable(lattice.EffectAbsentConfirmed))
	x.Remedy = finality.Magnitude{Value: 200, Unit: items}
	x.Meter = finality.Meter{Declared: true, Readable: true, Unit: items, Used: 100, Limit: 1000}
	if r := finality.Decide(x); r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide in a counted unit = %+v, want ELIGIBLE reserving 200", r)
	}
	x.Meter.Unit = hours
	if r := finality.Decide(x); r.Disposition != finality.Escalate || r.Reserve != 0 {
		t.Fatalf("Decide against a meter of another unit = %+v, want ESCALATE and nothing reserved", r)
	}
	x.Meter = finality.Meter{Declared: true, Readable: true, Unit: items, Used: 801, Limit: 1000}
	if r := finality.Decide(x); r.Disposition != finality.Escalate || r.Reserve != 0 {
		t.Fatalf("Decide past the limit of a counted unit = %+v, want ESCALATE and nothing reserved", r)
	}
}
