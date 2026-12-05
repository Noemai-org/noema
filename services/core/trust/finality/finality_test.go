package finality_test

// TRU-17 slice 1 (N1, REQ-TRU-014; INV-32, INV-31, INV-20): the decision table over the effect-state lattice, finality and the exposure meter. SYNTHETIC values only (AGENT-25): every
// window, envelope and amount below is a test value, never a Founder value (AGENT-16, FD-18).
//
// The table, from REQ-TRU-014: a contradiction escalates and contains; pending, unknown and uncertain states wait with a watch; a confirmed original effect or an existing correction is
// rejected; a confirmed absence is eligible only with declared irrevocable finality, or with a pack-declared residual-risk envelope that has room on the per-tenant exposure meter AFTER the
// revocability window; elapsed time alone is never finality; otherwise ESCALATE FINALITY_NOT_ESTABLISHED. An unreadable meter or an undeclared finality is not eligible (fail closed).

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

func roomyMeter() finality.Meter {
	return finality.Meter{Readable: true, Currency: "NGN", Used: 100, Limit: 1000}
}

func in(d lattice.Declaration) finality.Input {
	return finality.Input{Declaration: d, ConfirmedAt: t0, Now: t0.Add(48 * time.Hour), Remedy: finality.Amount{Minor: 200, Currency: "NGN"}, Meter: roomyMeter()}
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

// INV-32: a confirmed absence with declared irrevocable finality is eligible and uses no exposure.
func TestAConfirmedAbsenceWithIrrevocableFinalityIsEligibleAndReservesNothing(t *testing.T) {
	x := in(irrevocable(lattice.EffectAbsentConfirmed))
	x.Meter = finality.Meter{} // not even readable: irrevocable finality needs no meter
	x.ConfirmedAt = time.Time{}
	r := finality.Decide(x)
	if r.Disposition != finality.Eligible || r.Reserve != 0 || r.Reason != "" {
		t.Fatalf("Decide = %+v, want ELIGIBLE with nothing reserved", r)
	}
}

// INV-32: elapsed time alone is never finality. A revocable effect whose window has long passed, with no residual-risk envelope, is not eligible.
func TestElapsedTimeAloneIsNeverFinality(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Now = t0.Add(1000 * 24 * time.Hour)
	x.Meter = finality.Meter{Readable: true, Currency: "NGN", Used: 0, Limit: 0} // no envelope declared
	assertNotEstablished(t, finality.Decide(x))
}

// An undeclared finality is not eligible (fail closed): the absence is real but nothing says it can be acted on.
func TestAnUndeclaredFinalityIsNotEligible(t *testing.T) {
	assertNotEstablished(t, finality.Decide(in(lattice.Declaration{State: lattice.EffectAbsentConfirmed, Finality: lattice.Finality{Kind: lattice.Undeclared}})))
}

func assertNotEstablished(t *testing.T, r finality.Result) {
	t.Helper()
	if r.Disposition != finality.Escalate || r.Reason != finality.ReasonFinalityNotEstablished || r.Reserve != 0 {
		t.Fatalf("Decide = %+v, want ESCALATE %s and nothing reserved", r, finality.ReasonFinalityNotEstablished)
	}
}

// INV-31: a revocable effect is eligible only after its window and only with room in the envelope; the remedy is then reserved on the meter.
func TestARevocableEffectIsEligibleAfterItsWindowWithRoomOnTheMeter(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.Now = t0.Add(3601 * time.Second)
	r := finality.Decide(x)
	if r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide = %+v, want ELIGIBLE reserving 200", r)
	}
}

func TestTheWindowMustHavePassedNotJustBeenReached(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 3600))
	x.Now = t0.Add(3600 * time.Second) // exactly the end: not yet after it
	assertNotEstablished(t, finality.Decide(x))
	x.Now = t0.Add(10 * time.Second)
	assertNotEstablished(t, finality.Decide(x))
}

func TestAClockBeforeTheConfirmationOrAMissingConfirmationTimeIsNotEligible(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Now = t0.Add(-time.Hour)
	assertNotEstablished(t, finality.Decide(x))
	y := in(revocable(lattice.EffectAbsentConfirmed, 60))
	y.ConfirmedAt = time.Time{}
	assertNotEstablished(t, finality.Decide(y))
}

// The envelope's edge: a remedy that exactly fills the room is eligible, one more is not.
func TestARemedyThatExactlyFillsTheEnvelopeIsEligibleAndOneMoreIsNot(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Meter = finality.Meter{Readable: true, Currency: "NGN", Used: 800, Limit: 1000}
	x.Remedy.Minor = 200
	if r := finality.Decide(x); r.Disposition != finality.Eligible || r.Reserve != 200 {
		t.Fatalf("Decide = %+v, want ELIGIBLE reserving 200", r)
	}
	x.Remedy.Minor = 201
	assertNotEstablished(t, finality.Decide(x))
}

// REQ-TRU-014 failure behaviour: an unreadable meter is not eligible; a meter of another currency, or one already past its limit, is not either.
func TestAnUnreadableOrMismatchedOrOverfullMeterIsNotEligible(t *testing.T) {
	cases := map[string]finality.Meter{
		"unreadable":     {Readable: false, Currency: "NGN", Used: 0, Limit: 1000},
		"another unit":   {Readable: true, Currency: "USD", Used: 0, Limit: 1000},
		"already past":   {Readable: true, Currency: "NGN", Used: 1001, Limit: 1000},
		"no currency":    {Readable: true, Currency: "", Used: 0, Limit: 1000},
		"negative used":  {Readable: true, Currency: "NGN", Used: -1, Limit: 1000},
		"negative limit": {Readable: true, Currency: "NGN", Used: 0, Limit: -5},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			x := in(revocable(lattice.EffectAbsentConfirmed, 60))
			x.Meter = m
			assertNotEstablished(t, finality.Decide(x))
		})
	}
}

// A remedy with no amount, a negative amount or no currency is not a remedy: it reserves nothing and is not eligible through the envelope.
func TestARemedyThatIsNotAnAmountIsNotEligibleThroughTheEnvelope(t *testing.T) {
	for name, a := range map[string]finality.Amount{"zero": {Minor: 0, Currency: "NGN"}, "negative": {Minor: -1, Currency: "NGN"}, "no currency": {Minor: 5, Currency: ""}} {
		t.Run(name, func(t *testing.T) {
			x := in(revocable(lattice.EffectAbsentConfirmed, 60))
			x.Remedy = a
			assertNotEstablished(t, finality.Decide(x))
		})
	}
}

// A sum that would overflow cannot slip under the limit.
func TestAnAmountThatWouldOverflowTheMeterIsNotEligible(t *testing.T) {
	x := in(revocable(lattice.EffectAbsentConfirmed, 60))
	x.Meter = finality.Meter{Readable: true, Currency: "NGN", Used: 9007199254740990, Limit: 9007199254740991}
	x.Remedy.Minor = 9007199254740991
	assertNotEstablished(t, finality.Decide(x))
}

// A state the table does not know, or an empty input, escalates and acts on nothing (fail closed).
func TestAnUnknownStateEscalatesAndReservesNothing(t *testing.T) {
	for _, d := range []lattice.Declaration{{}, irrevocable(lattice.State("ELSEWHERE")), irrevocable(lattice.State("effect_absent_confirmed"))} {
		if r := finality.Decide(in(d)); r.Disposition != finality.Escalate || r.Reserve != 0 {
			t.Fatalf("Decide(%q) = %+v, want ESCALATE", d.State, r)
		}
	}
}

// INV-32 and REQ-TRU-014 acceptance, as a property over every state, finality, time, meter and remedy: whatever is eligible is either irrevocably final or inside its window-passed
// envelope; nothing reserved ever pushes the meter past its limit; nothing outside the one eligible state is eligible; and Decide is deterministic.
func TestNoRemedyIsEligibleOnElapsedTimeAloneOrBeyondTheEnvelope(t *testing.T) {
	states := lattice.States()
	kinds := []lattice.FinalityKind{lattice.Irrevocable, lattice.RevocableWithin, lattice.Undeclared}
	rapid.Check(t, func(rt *rapid.T) {
		s := states[rapid.IntRange(0, len(states)-1).Draw(rt, "state")]
		k := kinds[rapid.IntRange(0, 2).Draw(rt, "kind")]
		window := rapid.Int64Range(1, 100000).Draw(rt, "window")
		x := finality.Input{
			Declaration: lattice.Declaration{State: s, Finality: lattice.Finality{Kind: k, WindowSeconds: window}},
			ConfirmedAt: t0.Add(time.Duration(rapid.Int64Range(-5, 5).Draw(rt, "at")) * time.Hour),
			Now:         t0.Add(time.Duration(rapid.Int64Range(-100000, 400000).Draw(rt, "now")) * time.Second),
			Remedy:      finality.Amount{Minor: rapid.Int64Range(-5, 2000).Draw(rt, "remedy"), Currency: rapid.SampledFrom([]string{"NGN", "USD", ""}).Draw(rt, "rc")},
			Meter: finality.Meter{Readable: rapid.Bool().Draw(rt, "readable"), Currency: rapid.SampledFrom([]string{"NGN", "USD", ""}).Draw(rt, "mc"),
				Used: rapid.Int64Range(-5, 2000).Draw(rt, "used"), Limit: rapid.Int64Range(-5, 2000).Draw(rt, "limit")},
		}
		if k != lattice.RevocableWithin {
			x.Declaration.Finality.WindowSeconds = 0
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
		switch k {
		case lattice.Irrevocable:
			if r.Reserve != 0 {
				rt.Fatalf("an irrevocable effect reserved %d", r.Reserve)
			}
		case lattice.RevocableWithin:
			end := x.ConfirmedAt.Add(time.Duration(window) * time.Second)
			if x.ConfirmedAt.IsZero() || !x.Now.After(end) {
				rt.Fatalf("%+v: eligible with the window not passed", x)
			}
			m := x.Meter
			if !m.Readable || m.Currency == "" || m.Currency != x.Remedy.Currency || x.Remedy.Minor <= 0 || m.Used < 0 || m.Limit < 0 || m.Used > m.Limit || x.Remedy.Minor > m.Limit-m.Used {
				rt.Fatalf("%+v: eligible outside the envelope", x)
			}
			if r.Reserve != x.Remedy.Minor || m.Used+r.Reserve > m.Limit {
				rt.Fatalf("%+v: reserved %d", x, r.Reserve)
			}
		default:
			rt.Fatalf("%+v: an undeclared finality was eligible", x)
		}
	})
}

// A revocable declaration with no positive window is no declaration (the lattice loader refuses one; the table refuses it too): it is not eligible.
func TestARevocableDeclarationWithoutAPositiveWindowIsNotEligible(t *testing.T) {
	for _, w := range []int64{0, -1} {
		assertNotEstablished(t, finality.Decide(in(revocable(lattice.EffectAbsentConfirmed, w))))
	}
}
