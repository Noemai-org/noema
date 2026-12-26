package modegate_test

// EXE-18 (REQ-TRU-017; INV-12; A2121, A2116): a handoff about no capability is open when any pack of the tenant's set is live. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// gateWith is the gate of another pack of the tenant, with its own caps.
func (w *world) gateWith(c modes.Caps) (*modegate.TrustGate, *caps) {
	w.t.Helper()
	own := &caps{c: c}
	g, err := modegate.NewTrustGate(trustCaps{own}, w.clk)
	if err != nil {
		w.t.Fatal(err)
	}
	return g, own
}

func (w *world) asked(h *modegate.HandoffGate, tenant, capability string) (modes.Mode, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(w.t)) }()
	return h.ModeInForce(ctx(w.t), tx, tenant, capability)
}

func TestEveryPackOfTheTenantIsAskedForAHandoffAboutNothing(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	idle, idleCaps := w.gateWith(modes.Caps{Pack: modes.Off, Tier: modes.Governed, Policy: modes.Governed}) // its pack does not declare the capability
	for name, set := range map[string][]*modegate.TrustGate{"the live pack first": {w.tgate, idle}, "the live pack last": {idle, w.tgate}} {
		h, err := modegate.NewHandoffGate(idle, map[string][]*modegate.TrustGate{tenantA: set})
		if err != nil {
			t.Fatal(err)
		}
		if m, err := w.asked(h, tenantA, ""); err != nil || m != modes.Assisted {
			t.Errorf("%s: %s, %v; want ASSISTED, and never GOVERNED", name, m, err)
		}
		if m, err := w.asked(h, tenantA, capID); err != nil || m != modes.Off {
			t.Errorf("%s, a capability that the asking pack does not declare: %s, %v; want OFF", name, m, err)
		}
		if m, err := w.asked(h, tenantB, ""); err != nil || m != modes.Shadow {
			t.Errorf("%s, a tenant with no set: %s, %v; want the asking pack's own answer, SHADOW", name, m, err)
		}
		idleCaps.fail = capID
		if m, err := w.asked(h, tenantA, ""); err == nil || m != modes.Off {
			t.Errorf("%s, one pack's caps cannot be read: %s, %v; want an error", name, m, err)
		}
		idleCaps.fail = ""
	}
	one, err := modegate.NewHandoffGate(w.tgate, nil) // the process's one pack: its own gate answers for the tenant
	if err != nil {
		t.Fatal(err)
	}
	if m, err := w.asked(one, tenantA, ""); err != nil || m != modes.Assisted {
		t.Errorf("one pack and no set: %s, %v; want ASSISTED", m, err)
	}
}

func TestAHandoffGateWithAPartMissingIsRefused(t *testing.T) {
	w := newWorld(t)
	if _, err := modegate.NewHandoffGate(nil, nil); !errors.Is(err, modegate.ErrConfig) {
		t.Errorf("no gate of its own: %v", err)
	}
	if _, err := modegate.NewHandoffGate(w.tgate, map[string][]*modegate.TrustGate{tenantA: {w.tgate, nil}}); !errors.Is(err, modegate.ErrConfig) {
		t.Errorf("a pack with no gate: %v", err)
	}
	if m, err := (*modegate.HandoffGate)(nil).ModeInForce(ctx(t), nil, tenantA, ""); !errors.Is(err, modegate.ErrConfig) || m != modes.Off {
		t.Errorf("a gate that was not built: %s, %v", m, err)
	}
}
