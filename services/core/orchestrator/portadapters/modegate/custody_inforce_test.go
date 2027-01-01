package modegate_test

// SEC-24 (A2017, A2131; REQ-SEC-005, REQ-TRU-017; INV-03, INV-12): the mode a handoff names is the mode the grants are issued under, so while the key custody has lapsed a GOVERNED capability is named
// ASSISTED and never GOVERNED. A handoff must not read GOVERNED when no grant would be issued as GOVERNED. SYNTHETIC. Written before the fix and seen failing.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func (w *world) inForceOn(g *modegate.TrustGate, tenant, capability string) (modes.Mode, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(w.t)) }()
	return g.ModeInForce(ctx(w.t), tx, tenant, capability)
}

func TestAHandoffNamesAssistedWhileTheKeyCustodyHasLapsed(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	al := &alerts{}

	// no anchor of the tenant's chain: the custody has lapsed
	lapsed := w.gatedBy(t, w.custody(t, nil), al)
	if got, err := w.inForceOn(lapsed, tenantA, capID); err != nil || got != modes.Assisted {
		t.Errorf("custody lapsed (no anchor): the handoff names %s, %v; want ASSISTED", got, err)
	}
	if got, err := w.inForceOn(lapsed, tenantA, ""); err != nil || got != modes.Assisted {
		t.Errorf("custody lapsed, a handoff about no capability: %s, %v; want ASSISTED", got, err)
	}
	// a signer on a key file: the custody has lapsed whatever the anchors say
	n := w.clk.Now().Add(-time.Minute)
	w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
	filed := w.gatedBy(t, w.custody(t, func(c *modegate.KeyCustodyConfig) {
		c.Base.Signers = map[string]signer.Signer{"core-trust": fileLike{}, "core-execution": managedLike{}}
	}), al)
	if got, err := w.inForceOn(filed, tenantA, capID); err != nil || got != modes.Assisted {
		t.Errorf("custody lapsed (key file): %s, %v; want ASSISTED", got, err)
	}
	// a gate that was given no custody facts at all is a lapse on a real tenant, never a pass
	if got, err := w.inForceOn(w.tgate, tenantA, capID); err != nil || got != modes.Assisted {
		t.Errorf("a gate with no custody facts: %s, %v; want ASSISTED", got, err)
	}
	// custody held: GOVERNED stands
	held := w.gatedBy(t, w.custody(t, nil), al)
	if got, err := w.inForceOn(held, tenantA, capID); err != nil || got != modes.Governed {
		t.Errorf("custody held: %s, %v; want GOVERNED", got, err)
	}
	// reading the mode raises no alert: the alert is the grant's (a read is made by every handoff)
	if al.count() != 0 {
		t.Errorf("%d alerts from reading the mode, want none", al.count())
	}
}

func TestACustodyLapseNeverRaisesOrChangesTheModeOfAHandoff(t *testing.T) {
	// a synthetic tenant is not touched (A1894), and ASSISTED and SHADOW are never raised or lowered
	ws := newWorld(t)
	ws.set(tenantA, 0, true, modes.WriteGoverned)
	if got, err := ws.inForceOn(ws.gatedBy(t, ws.custody(t, nil), &alerts{}), tenantA, capID); err != nil || got != modes.Governed {
		t.Errorf("synthetic tenant: %s, %v; want GOVERNED", got, err)
	}
	for write, want := range map[modes.WriteMode]modes.Mode{modes.WriteAssisted: modes.Assisted, modes.WriteShadow: modes.Shadow} {
		wr := newRealWorld(t)
		wr.set(tenantA, 0, true, write)
		if got, err := wr.inForceOn(wr.gatedBy(t, wr.custody(t, nil), &alerts{}), tenantA, capID); err != nil || got != want {
			t.Errorf("%s on a real tenant under a lapse: %s, %v; want %s", write, got, err, want)
		}
	}
	// another tenant's custody does not count: a result planted for tenant B leaves tenant A lapsed
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	n := w.clk.Now().Add(-time.Minute)
	w.plant(t, tenantB, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
	if got, err := w.inForceOn(w.gatedBy(t, w.custody(t, nil), &alerts{}), tenantA, capID); err != nil || got != modes.Assisted {
		t.Errorf("another tenant's anchor: %s, %v; want ASSISTED", got, err)
	}
}
