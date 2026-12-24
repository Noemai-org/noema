package intake

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// A789 (interim, relayed; REQ-RES-004, REQ-RES-002; INV-16, INV-20; SOT-C-37, applied as the fail-closed reading): a CONFIRMED REVERSAL freezes the target in T10 the way a contradiction does.
// A1965: no write passes after it, whatever the pack allows under a freeze; reads go on. T10 sets the freeze for the check of the plan (T14) too. All data is SYNTHETIC.

func compensation(allowed ...string) *fake {
	return &fake{rec: Reconciliation{Classification: reconcile.CompensationConfirmed, AllowedUnderFreeze: allowed}}
}

func TestAConfirmedCompensationSetsFrozenInT10(t *testing.T) {
	f := compensation(tCreateCap)
	ev := newEv(t, f).withCapability(tWriteCap)
	d, trace := run(t, ev, decide.T10Reconciliation)
	stopped(t, "a confirmed compensation, a write the pack does not allow under the freeze", d, trace, decide.T10Reconciliation, decide.Escalate, []string{"TARGET_FROZEN"}, escalateAtT10)
	if !ev.frozen || len(ev.allowedUnderFreeze) != 0 {
		t.Errorf("frozen %v, allowed %v; want the freeze, and nothing allowed, for the check of the plan (T14)", ev.frozen, ev.allowedUnderFreeze)
	}
}

func TestAConfirmedCompensationStopsAWriteThePackAllowsUnderAFreezeAndLetsReadsGoOn(t *testing.T) {
	d, trace := run(t, newEv(t, compensation(tCreateCap)).withCapability(tCreateCap), decide.T10Reconciliation)
	stopped(t, "a confirmed compensation, a capability allowed under a freeze", d, trace, decide.T10Reconciliation, decide.Escalate, []string{"TARGET_FROZEN"}, escalateAtT10)
	_, trace = run(t, newEv(t, compensation(tCreateCap)), decide.T10Reconciliation)
	wentOn(t, "a confirmed compensation, no capability named (a read)", trace, decide.T10Reconciliation)
}

func TestTheAllowListDefaultIsEmptyAndRefusesEveryOtherWrite(t *testing.T) {
	for _, id := range []string{tCreateCap, tWriteCap, "sim.cap.anything_else"} {
		ev := newEv(t, compensation()).withCapability(id)
		d, trace := run(t, ev, decide.T10Reconciliation)
		stopped(t, "a confirmed compensation and no allow-list: "+id, d, trace, decide.T10Reconciliation, decide.Escalate, []string{"TARGET_FROZEN"}, escalateAtT10)
	}
}

func TestOtherSettledClassificationsAreNotFrozenByThisRule(t *testing.T) {
	for _, c := range []reconcile.Classification{reconcile.SuccessConfirmed, reconcile.RejectedConfirmed, reconcile.CompensationPending} {
		f := &fake{rec: Reconciliation{Classification: c}}
		ev := newEv(t, f).withCapability(tWriteCap)
		_, trace := run(t, ev, decide.T10Reconciliation)
		wentOn(t, string(c), trace, decide.T10Reconciliation)
		if ev.frozen {
			t.Errorf("%s froze the target", c)
		}
	}
}
