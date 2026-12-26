package modegate_test

// TRU-21 (REQ-TRU-017, REQ-EXE-010; INV-34): the caps of the composition. Real PostgreSQL for the qualification read. SYNTHETIC values.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

type registry map[string]bool // capability -> prohibited

func (r registry) Registered(id string) bool   { _, ok := r[id]; return ok }
func (r registry) IsProhibited(id string) bool { return r[id] }

func (w *world) qualify(tenant, connector, command, tier string, validFor time.Duration) {
	w.t.Helper()
	now := w.clk.Now().UTC()
	rec := `{"connector_id":"` + connector + `","command":"` + command + `","tier":"` + tier + `","qualified_at":"` + now.Format("2006-01-02T15:04:05Z") + `","valid_until":"` + now.Add(validFor).Format("2006-01-02T15:04:05Z") + `"}`
	tx, err := w.admins[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx(w.t)) //nolint:errcheck // committed below on success
	if _, err := tx.Exec(ctx(w.t), `SELECT connector_qualification_provision($1::bytea)`, []byte(rec)); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx(w.t)); err != nil {
		w.t.Fatal(err)
	}
}

func govern(cap string) modegate.GovernedBinding {
	return func(id string) (string, string, bool) {
		if id == cap {
			return "synthetic-conn", "synthetic.write", true
		}
		return "", "", false
	}
}

// caps reads the caps of one capability in a transaction of the tenant's trust login.
func (w *world) packCaps(p *modegate.PackCaps, tenant, capability string) (modes.Caps, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx(w.t)) //nolint:errcheck // a read
	return p.Caps(ctx(w.t), tx, tenant, capability)
}

// The pack caps what it registers: an unregistered or a prohibited capability is OFF, a registered one is not capped by the pack.
func TestThePackCapIsWhatItRegisters(t *testing.T) {
	w := newWorld(t)
	w.choose(tenantA, "", 0)
	p, err := modegate.NewPackCaps(packRef, registry{capID: false, "tst.cap.banned": true}, govern(""), console, modes.Governed, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]modes.Mode{capID: modes.Governed, "tst.cap.banned": modes.Off, "tst.cap.unknown": modes.Off} {
		c, err := w.packCaps(p, tenantA, id)
		if err != nil || c.Pack != want {
			t.Errorf("%s: pack cap %s (%v), want %s", id, c.Pack, err, want)
		}
	}
}

// console is a pack that hands over to the operator console.
var console = &packdoc.Handoff{Console: true}

// A1996 (REQ-TRU-017; SoT §39 "No silent downgrade"): under a pack that does not hand over to the console a stored GOVERNED is held at ASSISTED, and the answer names the pack as what holds it. Every lower mode is as it was.
func TestAPackWithNoHandoffHoldsAStoredGovernedAtAssistedAndSaysSo(t *testing.T) {
	w := newWorld(t)
	w.choose(tenantA, "", 0)
	for _, declared := range []*packdoc.Handoff{console, nil, {Connector: true}, {}} {
		hands := declared == console
		p, err := modegate.NewPackCaps(packRef, registry{capID: false, "tst.cap.banned": true}, govern(""), declared, modes.Governed, w.clk)
		if err != nil {
			t.Fatal(err)
		}
		c, err := w.packCaps(p, tenantA, capID)
		if err != nil {
			t.Fatal(err)
		}
		for m := modes.Off; m <= modes.Governed; m++ {
			want, by := m, 0
			if m == modes.Governed && !hands {
				want, by = modes.Assisted, 1
			}
			got, held := modes.Effective(m, c)
			if got != want || len(held) != by || (by == 1 && held[0] != modes.CapPack) {
				t.Errorf("hands over %v, stored %s: in force %s held by %v, want %s", hands, m, got, held, want)
			}
			if why := map[bool]modes.HoldReason{false: modes.HoldNoHandoff}[hands]; c.Hold != why || c.PackVersion != packRef {
				t.Errorf("hands over %v: held for %q under %q, want %q under %q", hands, c.Hold, c.PackVersion, why, packRef)
			}
		}
		if c, err := w.packCaps(p, tenantA, "tst.cap.banned"); err != nil || c.Pack != modes.Off {
			t.Errorf("hands over %v: a prohibited capability %+v %v", hands, c, err)
		}
	}
}

// A write that is not a governed write has no connector tier cap; the policy cap is the composition's value, whatever it is.
func TestANonGovernedWriteHasNoTierCapAndThePolicyCapIsTheCompositions(t *testing.T) {
	w := newWorld(t)
	for _, pc := range []modes.Mode{modes.Off, modes.Assisted, modes.Governed} {
		p, err := modegate.NewPackCaps(packRef, registry{capID: false}, govern(""), console, pc, w.clk)
		if err != nil {
			t.Fatal(err)
		}
		c, err := w.packCaps(p, tenantA, capID)
		if err != nil || c.Tier != modes.Governed || c.Policy != pc {
			t.Errorf("policy %s: %+v %v", pc, c, err)
		}
	}
}

// REQ-EXE-010: a governed write is capped by its connector's newest qualification: A is GOVERNED, B is ASSISTED, C or none or expired is SHADOW; the newest record counts, not the best.
func TestAGovernedWriteIsCappedByItsConnectorsTier(t *testing.T) {
	w := newWorld(t)
	p, err := modegate.NewPackCaps(packRef, registry{capID: false}, govern(capID), console, modes.Governed, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := w.packCaps(p, tenantA, capID); err != nil || c.Tier != modes.Shadow {
		t.Fatalf("no qualification: %+v %v", c, err)
	}
	w.qualify(tenantA, "synthetic-conn", "synthetic.write", "A", time.Hour)
	if c, err := w.packCaps(p, tenantA, capID); err != nil || c.Tier != modes.Governed {
		t.Fatalf("tier A: %+v %v", c, err)
	}
	w.clk.Advance(time.Minute)
	w.qualify(tenantA, "synthetic-conn", "synthetic.write", "B", time.Hour)
	if c, err := w.packCaps(p, tenantA, capID); err != nil || c.Tier != modes.Assisted {
		t.Fatalf("re-qualified at B (the newest counts): %+v %v", c, err)
	}
	w.clk.Advance(2 * time.Hour)
	if c, err := w.packCaps(p, tenantA, capID); err != nil || c.Tier != modes.Shadow {
		t.Fatalf("expired: %+v %v", c, err)
	}
	// another tenant's qualification is invisible
	if c, err := w.packCaps(p, tenantB, capID); err != nil || c.Tier != modes.Shadow {
		t.Fatalf("tenant B: %+v %v", c, err)
	}
}

// The constructor refuses a missing part.
func TestPackCapsRefusesAMissingPart(t *testing.T) {
	w := newWorld(t)
	if _, err := modegate.NewPackCaps("", registry{}, govern(""), console, modes.Governed, w.clk); err == nil {
		t.Error("no pack version")
	}
	if _, err := modegate.NewPackCaps(packRef, nil, govern(""), console, modes.Governed, w.clk); err == nil {
		t.Error("no registry")
	}
	if _, err := modegate.NewPackCaps(packRef, registry{}, nil, console, modes.Governed, w.clk); err == nil {
		t.Error("no governed binding")
	}
	if _, err := modegate.NewPackCaps(packRef, registry{}, govern(""), console, modes.Governed, nil); err == nil {
		t.Error("no clock")
	}
	if _, err := modegate.NewPackCaps(packRef, registry{}, govern(""), console, modes.Mode(9), w.clk); err == nil {
		t.Error("a policy cap that is not a mode")
	}
}
