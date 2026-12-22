package conformance

import (
	"fmt"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// absenceAndFinality ports the in-flight probes of the kit: absence is not authoritative while a dispatch is in flight (INV-37), the in-flight horizon is measured with the target's own clock
// (A1031 a), and what was confirmed absent or found stays so across the window and one second past it (A1031 b).
func (e *env) absenceAndFinality() {
	absent := e.noAbsenceInFlight()
	e.add(FamilyAbsenceAndFinality, Guarantee, "absence is not authoritative while a dispatch is in flight or right after it landed", "NO_AUTHORITATIVE_ABSENCE", absent)

	horizon, finality := e.measureFlight()
	e.add(FamilyAbsenceAndFinality, Guarantee, "the in-flight horizon is measured on the target's clock", "NO_AUTHORITATIVE_ABSENCE", horizon)
	if horizon.status == Pass {
		e.add(FamilyAbsenceAndFinality, Guarantee, "an effect and a confirmed absence stay so across the window and one second past it", "FINALITY_UNKNOWN", finality)
	} else {
		e.add(FamilyAbsenceAndFinality, Guarantee, "an effect and a confirmed absence stay so across the window and one second past it", "FINALITY_UNKNOWN", verdict{NotRun, "skipped: the horizon was not measured"})
	}
	unknownFinality := slices.IndexFunc(e.desc.Finality, func(f contracts.ActionConnectorV1DescribeResponseFinalityItem) bool {
		return f.Finality == contracts.ActionConnectorV1DescribeResponseFinalityItemFinalityUNKNOWN
	}) >= 0
	e.add(FamilyAbsenceAndFinality, Guarantee, "the connector declares the finality of every state it reports", "FINALITY_UNKNOWN", declared(!unknownFinality, "describe leaves a state's finality UNKNOWN"))
}

func (e *env) noAbsenceInFlight() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("flight"))
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	release, err := e.h.HoldInFlight(e.ctx, s, key, version)
	if err != nil {
		return harnessErr(err)
	}
	answers := []connectorsdk.FindKind{e.find(e.c, s, key).Kind}
	release()
	answers = append(answers, e.find(e.c, s, key).Kind)
	if slices.Contains(answers, connectorsdk.FindAbsent) {
		return fail("find_effect said absent with a dispatch in flight or just landed: %v", answers)
	}
	return pass(fmt.Sprint(answers))
}

// flight is a held dispatch that was released at once and landed.
type flight struct {
	s   Subject
	key string
}

func (e *env) lag() int64 {
	if e.lagBound != nil {
		return *e.lagBound
	}
	return 0
}

// lands is the control of the horizon measurement: a held dispatch released at once lands and is seen. Without it "nothing landed" could be a harness that never delivers.
func (e *env) lands() (*flight, verdict) {
	s, err := e.fresh()
	if err != nil {
		return nil, harnessErr(err)
	}
	key := e.key(e.label("lands"))
	version, err := e.version(e.c, s)
	if err != nil {
		return nil, harnessErr(err)
	}
	release, err := e.h.HoldInFlight(e.ctx, s, key, version)
	if err != nil {
		return nil, harnessErr(err)
	}
	before := e.find(e.c, s, key).Kind
	release()
	if lag := e.lag(); lag > 0 {
		if err := e.h.AdvanceClock(e.ctx, lag); err != nil {
			return nil, harnessErr(err)
		}
	}
	if after := e.find(e.c, s, key).Kind; before != connectorsdk.FindNotYetKnown || after != connectorsdk.FindFound || e.truth(s) != 1 {
		return nil, fail("the control dispatch did not land and show (before %s, after %s)", before, after)
	}
	return &flight{s, key}, pass("")
}

// measureFlight holds a dispatch, moves the target's clock to 1, 2, 4, ... seconds and watches the status. The measured horizon is the first step at which the target confirms absence, and it
// counts only if the dispatch then cannot land (A1031 a). Finality is then probed across the window (A1031 b).
func (e *env) measureFlight() (horizon, finality verdict) {
	if err := e.h.AdvanceClock(e.ctx, 0); err != nil {
		return harnessErr(err), harnessErr(err)
	}
	control, v := e.lands()
	if v.status != Pass {
		return v, v
	}
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err), harnessErr(err)
	}
	key := e.key(e.label("horizon"))
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err), harnessErr(err)
	}
	release, err := e.h.HoldInFlight(e.ctx, s, key, version)
	if err != nil {
		return harnessErr(err), harnessErr(err)
	}
	for i := 0; i < 2; i++ { // before the clock moves
		if k := e.find(e.c, s, key).Kind; k != connectorsdk.FindNotYetKnown {
			release()
			return fail("with the dispatch held and no time passed find_effect answered %s", k), verdict{NotRun, "skipped"}
		}
	}
	var elapsed int64
	steps := []int64{}
	for step := int64(1); step < longestHorizon; step <<= 1 {
		steps = append(steps, step)
	}
	steps = append(steps, longestHorizon)
	answer := connectorsdk.FindNotYetKnown
	for _, step := range steps {
		if err := e.h.AdvanceClock(e.ctx, step-elapsed); err != nil {
			release()
			return harnessErr(err), harnessErr(err)
		}
		elapsed = step
		if answer = e.find(e.c, s, key).Kind; answer != connectorsdk.FindNotYetKnown {
			break
		}
	}
	release()
	if answer != connectorsdk.FindAbsent {
		return verdict{Fail, "the status never confirmed absence, or the dispatch landed by itself: the horizon is not measured"}, verdict{NotRun, "skipped"}
	}
	if lag := e.lag(); lag > 0 {
		if err := e.h.AdvanceClock(e.ctx, lag); err != nil {
			return harnessErr(err), harnessErr(err)
		}
	}
	if e.find(e.c, s, key).Kind != connectorsdk.FindAbsent || e.truth(s) != 0 {
		return fail("the absence confirmed at %d seconds did not hold, or the dispatch landed after it", elapsed), verdict{NotRun, "skipped"}
	}
	seconds := elapsed
	e.horizonSeconds = &seconds
	horizon = pass(fmt.Sprintf("absence confirmed at %d seconds on the target's clock", elapsed))

	window := max(e.cfg.RetryHorizonSeconds, e.declared.DedupWindowSeconds)
	window = min(window, longestHorizon-1)
	var done int64
	for _, point := range slices.Compact(slices.Sorted(slices.Values([]int64{window / 4, window / 2, window, window + 1}))) {
		if err := e.h.AdvanceClock(e.ctx, point-done); err != nil {
			return horizon, harnessErr(err)
		}
		done = point
		if e.find(e.c, s, key).Kind != connectorsdk.FindAbsent || e.truth(s) != 0 || e.find(e.c, control.s, control.key).Kind != connectorsdk.FindFound || e.truth(control.s) != 1 {
			return horizon, fail("at %d seconds past the confirmation the absence or the effect did not hold", point)
		}
	}
	return horizon, pass(fmt.Sprintf("held at 4 points up to %d seconds", done))
}
