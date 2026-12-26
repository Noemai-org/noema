package main

// EXE-12 (REQ-EXE-008, REQ-OPS-002, PUS-06; INV-03, INV-12, INV-17; A2268): a scope of the brake is seen by the running core with no restart, in either direction, as the tenant's switch is
// (exe10_switch_no_restart_test.go, whose world this is: one Trust half and one Execution half, built once). With the scope engaged Trust issues no grant for it, an unspent grant is voided and no
// write reaches the target; the operator's certificate alone cannot start it again; after a person's clear a new grant is issued and dispatched, and the voided grant stays dead. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/record/chain"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// writesAsked counts the writes that reached the target. A scope is read inside the spend, after the read that revalidates the grant (E7), so that read may still reach the target while the scope is engaged; a write never does.
func (w *swtWorld) writesAsked(t *testing.T) (n int) {
	t.Helper()
	for _, c := range w.tg.commands(t) {
		if c.Operation == "create_case" {
			n++
		}
	}
	return n
}

func TestEXE12TheRunningCoreStopsAndResumesAScopeWithNoRestart(t *testing.T) {
	for name, sc := range map[string]brake.Scope{"the capability": {Kind: brake.Capability, Key: tstCreate}, "the principal": {Kind: brake.Principal, Key: g2pPrincipal}} {
		t.Run(name, func(t *testing.T) {
			w := newSwtWorld(t)
			certificate := controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: swtOperator}
			w.dispatched(t, "before the engage", w.granted(t, w.newWrite(t)))
			unspent := w.granted(t, w.newWrite(t))

			if err := w.sw.Engage(g2pCtx(t), g2pTenant, swtCorr, sc, certificate); err != nil {
				t.Fatalf("engage: %v", err)
			}
			issued, attempts, writes := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), w.writesAsked(t)
			stopped := w.newWrite(t)
			refused := func(when string) {
				t.Helper()
				if res, err := w.record.Record(g2pCtx(t), stopped.req); !errors.Is(err, trustrecorder.ErrWritesDisabled) || len(res.GrantIDs) != 0 {
					t.Errorf("%s: Trust's record %+v, %v; want ErrWritesDisabled and no grant", when, res, err)
				}
			}
			refused("engaged")
			if run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, unspent); err != nil || run.Void != string(controller.VoidWritesDisabled) || run.ReceiptID != "" {
				t.Errorf("engaged: the unspent grant's run %+v, %v; want it voided WRITES_DISABLED", run, err)
			}
			if err := w.sw.Disengage(g2pCtx(t), g2pTenant, swtCorr, sc, certificate); !errors.Is(err, controlplane.ErrPersonRequired) {
				t.Errorf("a clear by the certificate alone: %v; want ErrPersonRequired", err)
			}
			refused("after the certificate's refused clear")
			if i, a, c := w.eventsOf(t, "GRANT_ISSUED", ""), w.eventsOf(t, "DISPATCH_ATTEMPTED", ""), w.writesAsked(t); i != issued || a != attempts || c != writes {
				t.Fatalf("engaged: GRANT_ISSUED %d to %d, DISPATCH_ATTEMPTED %d to %d, writes asked of the target %d to %d; want no change", issued, i, attempts, a, writes, c)
			}

			if err := w.sw.Disengage(g2pCtx(t), g2pTenant, swtCorr, sc, swtPerson("tok_swtscope1")); err != nil {
				t.Fatalf("a person's clear: %v", err)
			}
			w.dispatched(t, "after the clear", w.granted(t, stopped))
			if run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), g2pTenant, unspent); err != nil || run.ReceiptID != "" || w.eventsOf(t, "DISPATCH_ATTEMPTED", unspent) != 0 {
				t.Errorf("after the clear: the voided grant's run %+v, %v; want no receipt and no dispatch", run, err)
			}
			if got := len(w.tg.state(t).Cases); got != 2 {
				t.Errorf("the target holds %d cases; want 2: one write before the engage and one after the clear", got)
			}
			if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
				t.Errorf("the Record does not verify: %v", err)
			}
		})
	}
}
