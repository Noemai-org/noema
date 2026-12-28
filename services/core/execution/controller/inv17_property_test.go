package controller_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326; SR2 on noema#1917): INV-17, the clauses the row's first property does not cover. Before every write Execution checks the signature, the
// tenant (scope), the plan hash, the capability, the parameters, that the capability is registered, not prohibited and has an adapter, and that the grant is unspent. Whatever one of
// these defects is, nothing reaches the target and nothing is spent; a grant with none of them reaches the target once, however often it is presented. SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func planDefect(name string, tweak func(*controller.PlanStep)) defect {
	return defect{name: name, prepare: fresh, world: func(w *World) { w.PlanTweak = tweak }}
}

func inv17Defects() []defect {
	out := []defect{defects[0]} // none: a valid grant, dispatched once
	for _, d := range defects {
		switch d.name {
		case "a field changed after signing", "a signature of zeros", "a key the ledger does not know",
			"parameters that do not match, validly signed", "another tenant's grant, validly signed",
			"a capability that does not match, validly signed", "a plan that does not match, validly signed", "a grant the ledger never stored":
			out = append(out, d)
		}
	}
	return append(out,
		planDefect("a capability that is not registered", func(s *controller.PlanStep) { s.Registered = false }),
		planDefect("a capability that is prohibited", func(s *controller.PlanStep) { s.Prohibited = true }),
		planDefect("a capability with no adapter", func(s *controller.PlanStep) { s.AdapterExists = false }),
	)
}

func TestINV17EveryRevalidatedClauseRefusesTheWriteAndAValidGrantIsSpentOnce(t *testing.T) {
	all := inv17Defects()
	rapid.Check(t, func(rt *rapid.T) {
		checkINV03(rt, rapid.SampledFrom(all).Draw(rt, "defect"), rapid.SampledFrom(Modes()).Draw(rt, "fault"), rapid.IntRange(1, 4).Draw(rt, "presentations"))
	})
	for _, d := range all { // and with no seed at all, every defect once
		checkINV03(t, d, FaultNone, 3)
	}
}
