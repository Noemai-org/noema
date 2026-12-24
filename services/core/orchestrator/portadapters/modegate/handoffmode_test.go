package modegate_test

// EXE-18 (REQ-TRU-017, REQ-TRU-010; INV-12; A1855): the mode an ESCALATE names is the one in force now, by the rules the grants are issued under. All data is SYNTHETIC.

import (
	"testing"
	"time"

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

// HO's safer reading of A1891, for the Architect to confirm: a handoff about no capability is ASSISTED when at least one of the tenant's capabilities is in force at ASSISTED or GOVERNED, and SHADOW otherwise. It
// is never GOVERNED.
func TestAHandoffAboutNoCapabilityIsAssistedOnlyForATenantThatIsLive(t *testing.T) {
	w := newWorld(t)
	want := func(what string, m modes.Mode) {
		t.Helper()
		if got, err := w.inForce(tenantA, ""); err != nil || got != m {
			t.Errorf("%s: %s, %v; want %s", what, got, err, m)
		}
	}
	other := func(expected int64, write modes.WriteMode, until time.Time) {
		t.Helper()
		if _, err := w.store.Set(ctx(t), corr, op(tenantA, modes.AssuranceStepUp), modes.Request{CapabilityID: "tst.cap.another_write", ExpectedVersion: expected, ReadEnabled: true, WriteMode: write, Window: modes.Window{NotAfter: until}}); err != nil {
			t.Fatal(err)
		}
	}
	want("no setting at all", modes.Shadow)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	want("another tenant is live", modes.Shadow)
	w.set(tenantA, 0, true, modes.WriteOff)
	want("one in READ", modes.Shadow)
	w.set(tenantA, 1, true, modes.WriteShadow)
	want("one in SHADOW", modes.Shadow)
	other(0, modes.WriteAssisted, time.Time{})
	want("a second one in ASSISTED", modes.Assisted)
	w.caps.c.Tier = modes.Shadow
	want("ASSISTED under a cap of SHADOW", modes.Shadow)
	w.caps.c.Tier = modes.Governed
	other(1, modes.WriteGoverned, w.clk.Now().Add(time.Hour))
	want("one in GOVERNED", modes.Assisted)
	w.clk.Advance(time.Hour)
	want("its window is over", modes.Shadow)
	w.set(tenantA, 2, true, modes.WriteAssisted)
	want("live again", modes.Assisted)
	for _, id := range []string{capID, "tst.cap.another_write"} { // whichever is read first, and whatever the other says
		w.caps.fail = id
		if got, err := w.inForce(tenantA, ""); err == nil || got != modes.Off {
			t.Errorf("the caps of %s cannot be read: %s, %v; want an error", id, got, err)
		}
	}
	w.caps.fail = ""
	w.lower(tenantA, true, modes.WriteShadow)
	want("lowered to SHADOW", modes.Shadow)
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
	for _, id := range []string{capID, ""} {
		if got, err := w.tgate.ModeInForce(ctx(t), tx, tenantA, id); err == nil || got != modes.Off {
			t.Errorf("a closed transaction, capability %q: %s, %v", id, got, err)
		}
	}
	if _, err := (*modegate.TrustGate)(nil).ModeInForce(ctx(t), nil, tenantA, capID); err == nil {
		t.Error("a gate that was not built answered")
	}
}
