package main

// EXE-12 (REQ-EXE-008, REQ-OPS-002, PUS-06; INV-03, INV-12, INV-17; A2268): a scope of the brake is seen by the running core with no restart, in either direction, as the tenant's switch is
// (exe10_switch_no_restart_test.go, whose world this is: one Trust half and one Execution half, built once). With the scope engaged Trust issues no grant for it, an unspent grant is voided and no
// write reaches the target; the operator's certificate alone cannot start it again; after a person's clear a new grant is issued and dispatched, and the voided grant stays dead. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/record/chain"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestEXE12TheRunningCoreStopsAndResumesAScopeWithNoRestart(t *testing.T) {
	for _, name := range []string{"capability", "principal"} {
		t.Run(name, func(t *testing.T) {
			w := newSwtWorld(t)
			sc, start := ifScopes(w.rcvRig)[name], w.tg.effects(t)
			w.dispatched(t, "before the engage", w.granted(t, w.newWrite(t)))
			unspent := w.granted(t, w.newWrite(t))
			stopped := w.newWrite(t)

			if err := w.sw.Engage(rcvCtx(t), rcvTenant, swtCorr, sc, ifOperator); err != nil {
				t.Fatalf("engage: %v", err)
			}
			issued, attempts := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", "")
			writes, _ := w.px.Writes() // a scope is read inside the spend, after the read that revalidates the grant (E7): that read may reach the target while the scope is engaged; a write never does
			refused := func(when string) {
				t.Helper()
				if res, err := w.record.Record(rcvCtx(t), stopped.req); !errors.Is(err, trustrecorder.ErrWritesDisabled) || len(res.GrantIDs) != 0 {
					t.Errorf("%s: Trust's record %+v, %v; want ErrWritesDisabled and no grant", when, res, err)
				}
			}
			refused("engaged")
			if out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, unspent); err != nil || out.Void != controller.VoidWritesDisabled || out.Receipt != nil {
				t.Errorf("engaged: the unspent grant's run %+v, %v; want it voided WRITES_DISABLED", out, err)
			}
			if err := w.sw.Disengage(rcvCtx(t), rcvTenant, swtCorr, sc, ifOperator); !errors.Is(err, controlplane.ErrPersonRequired) {
				t.Errorf("a clear by the certificate alone: %v; want ErrPersonRequired", err)
			}
			refused("after the certificate's refused clear")
			n, _ := w.px.Writes()
			if i, a := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""); i != issued || a != attempts || n != writes {
				t.Fatalf("engaged: GRANT_ISSUED %d to %d, DISPATCH_ATTEMPTED %d to %d, writes asked of the target %d to %d; want no change", issued, i, attempts, a, writes, n)
			}

			if err := w.sw.Disengage(rcvCtx(t), rcvTenant, swtCorr, sc, ifPerson()); err != nil {
				t.Fatalf("a person's clear: %v", err)
			}
			w.dispatched(t, "after the clear", w.granted(t, stopped))
			if out, err := w.ctl.Execute(rcvCtx(t), rcvTenant, unspent); err != nil || out.Receipt != nil || w.eventsOf(t, "DISPATCH_ATTEMPTED", unspent) != 0 {
				t.Errorf("after the clear: the voided grant's run %+v, %v; want no receipt and no dispatch", out, err)
			}
			if got := w.tg.effects(t) - start; got != 2 {
				t.Errorf("the target holds %d new effects; want 2: one write before the engage and one after the clear", got)
			}
			if _, err := chain.Verify(rcvCtx(t), w.admin, rcvTenant); err != nil {
				t.Errorf("the Record does not verify: %v", err)
			}
		})
	}
}
