package intake

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// AMB-01 (US-07, EC-A13; REQ-TRU-003, REQ-AMB-001; INV-06, INV-12, INV-16): an intent whose message names one resource by its reference. All data is SYNTHETIC.

// runBoth runs T7 and T8 as they follow one another, with nothing after them.
func runBoth(t *testing.T, e *evaluation) (decide.Decision, []decide.TraceEntry) {
	t.Helper()
	var steps decide.Steps
	for i := range steps {
		steps[i] = func(context.Context) decide.StepResult { return decide.Continue() }
	}
	steps[decide.T7TargetResolution-1], steps[decide.T8BusinessOwnership-1] = e.t7, e.t8
	steps[decide.T9Evidence-1] = func(context.Context) decide.StepResult { return decide.FailStep(errAfter) }
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return decide.Evaluate(ctx, tVersion, steps)
}

func TestAMB01ANamedResourceThatIsNotTheirsIsRefusedAtOwnershipWhateverElseIsOpen(t *testing.T) {
	seen := map[string]bool{}
	for name, mut := range map[string]func(*evaluation, *f7){
		"somebody else's":         func(_ *evaluation, f *f7) { f.owned = false },
		"there is none":           func(_ *evaluation, f *f7) { f.owned, f.ownErr = false, ErrNotFound },
		"another part is missing": func(e *evaluation, f *f7) { f.owned = false; e.intent.View.RequiredSlots["amount"] = decide.SlotAbsent },
		"a flag is raised": func(e *evaluation, f *f7) {
			f.owned = false
			e.intent.View.MaterialFlags = []string{contradictsPriorTurn, "X"}
		},
		"another one is resolved": func(e *evaluation, f *f7) {
			f.owned = false
			e.intent.TargetRef = "ref_a"
			e.intent.View = resolvedView()
		},
	} {
		f := newFake()
		e := newEval(t, ambiguousView(), f, mut)
		e.intent.NamedRef = "ref_x"
		d, trace := runBoth(t, e)
		if d.Outcome() != decide.Reject || !slices.Equal(codes(d), []string{"NOT_FOUND_OR_NOT_AUTHORIZED"}) || len(trace) != int(decide.T8BusinessOwnership) {
			t.Errorf("%s: %s %v %v; want T8's refusal", name, d.Outcome(), codes(d), trace)
		}
		if !slices.Equal(f.calls, []string{"Ownership.OwnsTarget"}) || f.args[0] != t7Tenant+"/"+tPrincipal {
			t.Errorf("%s: read %v %v; want the owner alone, once, for the session", name, f.calls, f.args)
		}
		seen[fmt.Sprint(d.Outcome(), codes(d), d.Authority(), trace, f.calls)] = true
	}
	if len(seen) != 1 {
		t.Errorf("the refusals can be told apart: %v", seen)
	}
}

// The named one is what the person chose: it is not ranked against others, and it answers a contradiction with what they said before. Any other flag stays open.
func TestAMB01TheirOwnNamedResourceStandsWithoutARanking(t *testing.T) {
	for name, flags := range map[string][]string{"no flag": nil, "a contradiction": {contradictsPriorTurn}} {
		f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.Ambiguous, "")}
		e := newResolvedEval(t, f)
		e.intent.NamedRef, e.intent.View.MaterialFlags = e.intent.TargetRef, flags
		d, trace := runBoth(t, e)
		if len(trace) != int(decide.T9Evidence) || !slices.Equal(f.calls, []string{"Ownership.OwnsTarget"}) || e.resolution != nil {
			t.Errorf("%s: %s %v, read %v; want ownership asked and the next step reached", name, d.Outcome(), trace, f.calls)
		}
	}
	f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.Ambiguous, "")}
	e := newResolvedEval(t, f)
	e.intent.NamedRef, e.intent.View.MaterialFlags = e.intent.TargetRef, []string{contradictsPriorTurn, "X"}
	if d, _ := runStep(t, e, decide.T7TargetResolution); d.Outcome() != decide.Clarify {
		t.Errorf("another flag: %s; want it asked about", d.Outcome())
	}
}

// Theirs, but the intent did not resolve to it: the intent is asked about as any other. A read that fails is never an answer.
func TestAMB01ANamedResourceNeverResolvesTheIntentInTrust(t *testing.T) {
	e := newEval(t, ambiguousView(), newFake(), nil)
	e.intent.NamedRef = "ref_x"
	if d, trace := runStep(t, e, decide.T7TargetResolution); d.Outcome() != decide.Clarify || len(trace) != int(decide.T7TargetResolution) || e.intent.TargetRef != "" {
		t.Errorf("%s %v; want the question", d.Outcome(), trace)
	}
	f := newFake()
	f.ownErr = errFake
	e = newEval(t, ambiguousView(), f, nil)
	e.intent.NamedRef = "ref_x"
	d, trace := runStep(t, e, decide.T7TargetResolution)
	failed(t, "no answer", d, trace, decide.T7TargetResolution, decide.StepFailed)
}
