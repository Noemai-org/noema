package modegate_test

// TRU-RELEASE-2b (A2026; REQ-TRU-017, REQ-SEC-004; INV-12; SoT v1.18 §39): the Trust gate answers what mode a capability is in, after the caps, without asking for a grant, so a CONFIRM that asks
// the approver about a capability in SHADOW can make no request. It reads on the caller's transaction, the tenant's own. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func (w *world) modeOf(tenant, capability string) (modes.Mode, bool, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(w.t)) }()
	return w.tgate.Mode(ctx(w.t), tx, tenant, capability)
}

var _ recorder.ModeReader = (*modegate.TrustGate)(nil)

// A capability with no setting has no mode: configured is false, never OFF-by-default.
func TestACapabilityWithNoSettingHasNoMode(t *testing.T) {
	w := newWorld(t)
	if m, configured, err := w.modeOf(tenantA, capID); err != nil || configured || m != modes.Off {
		t.Fatalf("%v %v %v", m, configured, err)
	}
}

// The mode is the one in force: the setting capped by the three caps, and the window (a closed one is OFF).
func TestTheModeIsTheSettingAfterTheCaps(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	if m, configured, err := w.modeOf(tenantA, capID); err != nil || !configured || m != modes.Governed {
		t.Fatalf("governed: %v %v %v", m, configured, err)
	}
	w.caps.c = modes.Caps{Pack: modes.Governed, Tier: modes.Shadow, Policy: modes.Governed} // no current qualification caps a capability at SHADOW
	if m, _, err := w.modeOf(tenantA, capID); err != nil || m != modes.Shadow {
		t.Fatalf("capped: %v %v", m, err)
	}
	w.caps.c = modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}
	w.lower(tenantA, true, modes.WriteShadow)
	if m, _, err := w.modeOf(tenantA, capID); err != nil || m != modes.Shadow {
		t.Fatalf("shadow: %v %v", m, err)
	}
}

// Wrong tenant: the read is the login's tenant's own; another tenant's setting is never seen.
func TestTheModeOfAnotherTenantIsNeverSeen(t *testing.T) {
	w := newWorld(t)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	if _, configured, err := w.modeOf(tenantA, capID); err != nil || configured {
		t.Fatalf("tenant A saw tenant B's setting: configured %v err %v", configured, err)
	}
}
