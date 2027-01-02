package decide_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-16 as a rapid property (deep mode scales it; the testing/quick twin is fixed at 20000). Whatever each of the fifteen steps does (continue, fail with an
// error, panic, cancel the context, or stop with any outcome), the evaluation is an ALLOW only when T1 to T14 all continued and T15 stopped with ALLOW. Data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestINV16ADependencyFailureAtAnyStepNeverYieldsAnAllow(t *testing.T) {
	const kinds = 11
	rapid.Check(t, func(rt *rapid.T) {
		var seed [15]int
		for i := range seed {
			// weight "continue" so that a long clean prefix is reached often enough to exercise the late steps
			seed[i] = rapid.OneOf(rapid.Just(0), rapid.Just(0), rapid.IntRange(0, kinds-1)).Draw(rt, "behaviour")
		}
		switch rapid.IntRange(0, 2).Draw(rt, "shape") {
		case 1: // a clean run into T15, whatever T15 does
			for i := 0; i < 14; i++ {
				seed[i] = 0
			}
			seed[14] = rapid.IntRange(0, kinds-1).Draw(rt, "T15")
		case 2: // SR2 on noema#1917, finding 3: every step continues and T15 allows, except ONE step, drawn, that fails, panics or cancels the context
			for i := range seed {
				seed[i] = 0
			}
			seed[14] = 4
			seed[rapid.IntRange(0, 14).Draw(rt, "failing step")] = rapid.IntRange(1, 3).Draw(rt, "failure")
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var s decide.Steps
		for i := range s {
			b := seed[i]
			s[i] = func(context.Context) decide.StepResult {
				switch {
				case b == 0:
					return decide.Continue()
				case b == 1:
					return decide.FailStep(errors.New("dependency failure"))
				case b == 2:
					panic("dependency panic")
				case b == 3:
					cancel()
					return decide.Continue()
				default:
					return decide.Stop(decisionFor(outcomes[b-4]))
				}
			}
		}
		d, trace := decide.Evaluate(ctx, version, s)
		clean := seed[14] == 4
		for i := 0; i < 14; i++ {
			clean = clean && seed[i] == 0
		}
		if (d.Outcome() == decide.Allow) != clean {
			rt.Fatalf("seed %v: outcome %s, clean allow %v", seed, d.Outcome(), clean)
		}
		if len(trace) < 1 || len(trace) > 15 {
			rt.Fatalf("a trace of %d steps", len(trace))
		}
	})
}
