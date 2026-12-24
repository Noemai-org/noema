package modegate_test

// EXE-18 (REQ-TRU-017, REQ-TRU-010; INV-12; A1855): the mode an ESCALATE names is the one in force now, by the rules the grants are issued under. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func (w *world) inForce(tenant, capability string) (modes.Mode, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(w.t)) }()
	return w.tgate.ModeInForce(ctx(w.t), tx, tenant, capability)
}

func TestTheModeInForceIsTheSettingUnderItsCaps(t *testing.T) {
	w := newWorld(t)
	want := func(what string, m modes.Mode) {
		t.Helper()
		if got, err := w.inForce(tenantA, capID); err != nil || got != m {
			t.Errorf("%s: %s, %v; want %s", what, got, err, m)
		}
	}
	want("no setting", modes.Off)
	w.set(tenantA, 0, true, modes.WriteShadow)
	want("SHADOW", modes.Shadow)
	w.set(tenantA, 1, true, modes.WriteAssisted)
	want("ASSISTED", modes.Assisted)
	w.caps.c.Tier = modes.Shadow
	want("ASSISTED under a cap of SHADOW", modes.Shadow)
	w.caps.c = modes.Caps{}
	want("no cap given", modes.Off)
	w.caps.c = modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}
	if got, err := w.inForce(tenantB, capID); err != nil || got != modes.Off {
		t.Errorf("another tenant with no setting: %s, %v", got, err)
	}
	if got, err := w.inForce(tenantA, "tst.cap.another_write"); err != nil || got != modes.Off {
		t.Errorf("another capability: %s, %v", got, err)
	}
}

func TestAModeThatCannotBeReadIsAnError(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteAssisted)
	tx, err := w.trust[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if got, err := w.tgate.ModeInForce(ctx(t), tx, tenantA, capID); err == nil || got != modes.Off {
		t.Errorf("a closed transaction: %s, %v", got, err)
	}
	if _, err := (*modegate.TrustGate)(nil).ModeInForce(ctx(t), nil, tenantA, capID); err == nil {
		t.Error("a gate that was not built answered")
	}
}
