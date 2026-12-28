package main

// RES-04, A1965 (REQ-RES-004; US-13; INV-04, INV-19, INV-20, AGENT-08): a governed write during a contradiction or an unknown outcome, and a compensation that lands
// between the dispatch and the verification. The stack is res04_world_test.go's; the Outcome verifier is the rig's. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// r4Governed is the governed capability the rig writes with.
func r4Governed(t *testing.T) string {
	t.Helper()
	for _, d := range packDescriptors(t) {
		if d.GovernedWrite != nil && d.GovernedWrite.Archetype == "COMPENSATING" {
			return string(d.CapabilityId)
		}
	}
	t.Fatal("the shipped pack has no compensating write")
	return ""
}

// A1965, A2119, INV-20: a contradiction (a frozen target) or an unknown outcome that appears after the grant stops the governed write as a state that is not known.
func TestADoubtThatAppearsAfterTheGrantVoidsTheGovernedWrite(t *testing.T) {
	t.Parallel()
	doubts := r4Load(t).Doubts
	if len(doubts) < 2 {
		t.Fatalf("doubts %v; want a contradiction and an unknown outcome", doubts)
	}
	for state, doubt := range doubts {
		t.Run(state, func(t *testing.T) {
			w := newR4World(t, true)
			grant := w.granted(t)
			w.src.disagree(t, doubt)
			w.mustBeVoid(t, grant, 0, controller.VoidRevalidationFailed, "")
		})
	}
}

// A2119, INV-20: no pack can let a governed write go on against a frozen target. A pack that lists one as a step of its handoff, which is all that may be listed, does not load.
func TestAPackThatAllowsAGovernedWriteOnAFrozenTargetDoesNotLoad(t *testing.T) {
	v := tiVerified(t)
	for _, capability := range governedCapabilities(t) {
		if _, err := trustpack.LoadVerifiedWithLimits(r4Steps(t, v.Pack, capability), v.ActionGraphs, r4Listed(t, v.Limits, capability)); err == nil {
			t.Errorf("a pack that lists %s for a frozen target loaded", capability)
		}
	}
	if _, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, v.Limits); err != nil {
		t.Errorf("the pack as shipped: %v", err) // the control: the copy fails for its list alone
	}
}

// US-13: the compensation posts after the write was dispatched and before Outcome verifies it. The verdict is still what the target system holds, the compensation neither fails nor repeats the
// write, and every grant that was already issued for the target is void.
func TestACompensationBetweenTheDispatchAndTheVerificationStopsEveryLaterWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	held := w.tg.effects(t)
	first, second, third := w.granted(t), w.granted(t), w.granted(t)
	if out := w.execute(t, first); out.Void != "" || out.Receipt == nil {
		t.Fatalf("the first write: %+v", out)
	}

	w.src.compensate(t, "POSTED")

	if v := w.verdictOf(t, first); v != "ACHIEVED" {
		t.Fatalf("verdict %s; want ACHIEVED: the write is on the target system (Record %v)", v, w.events())
	}
	w.mustBeVoid(t, second, 1, controller.VoidStateChanged, controller.FactCompensation)
	w.mustBeVoid(t, third, 1, controller.VoidStateChanged, controller.FactCompensation)
	w.execute(t, first) // the spent grant, presented again
	if n, _ := w.px.Writes(); n != 1 || w.tg.effects(t) != held+1 {
		t.Errorf("the target system received the first write %d times and holds %d new effects; want once and one", n, w.tg.effects(t)-held)
	}
	if n := w.has("RECOVERY_REQUESTED", ""); n != 0 {
		t.Errorf("%d recovery requests for the write that was achieved; want none", n)
	}
	if _, err := chain.Verify(rcvCtx(t), w.admin, rcvTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}
