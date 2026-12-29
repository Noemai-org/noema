package main

// EXE-18 (REQ-TRU-017, REQ-TRU-010; INV-12; A2121, A2116): a handoff about no capability is open to a person when the TENANT is live, whichever pack of its set declares the live capability. The two
// real packs, a migrated PostgreSQL and the parts the composition builds. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

type packModeWorld struct {
	ctx   context.Context
	admin map[string]*pgxpool.Pool
	trust map[string]*pgxpool.Pool
	of    map[string]trustrecorder.HandoffModes // by the pack_ref whose Recorder asks
}

// newPackModeWorld builds the gates of the two real packs. ten_aa's set also holds the extra packs given.
func newPackModeWorld(t *testing.T, extra ...routedPack) *packModeWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &packModeWorld{ctx: ctx, admin: map[string]*pgxpool.Pool{}, trust: map[string]*pgxpool.Pool{}, of: map[string]trustrecorder.HandoffModes{}}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.admin[id], w.trust[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin"), testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
	}
	// Both tenants chose the console, so no GOVERNED is held for want of a destination.
	clk := clock.NewManual(time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC))
	store := &settings.Store{Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "packmodes", nil)}}
	console, err := settings.Parse([]byte(`{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONSOLE_ONLY","label":"SYNTHETIC"}`))
	if err != nil {
		t.Fatal(err)
	}
	for id, pool := range w.admin {
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := store.Set(ctx, tx, id, "operator:op_synthetic", "corr_packmodes", console)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	held := heldCustody(t, admin, "ten_aa", "ten_bb")
	router, reg, _ := packInputsFixture(t)
	for _, rp := range extra {
		router.tenants["ten_aa"].packs[rp.Ref] = rp
	}
	for _, p := range realPacks[:2] {
		rp := router.tenants["ten_aa"].packs[p.ref]
		parts, ok := reg.PartsOfSetRef("ten_aa", p.ref)
		if !ok {
			t.Fatalf("no parts of %s", p.ref)
		}
		own, err := packInputsIn(trustInputsIn{Tenants: []string{"ten_aa"}}, rp, parts)
		if err != nil {
			t.Fatal(err)
		}
		in := decInputs(t, nil)
		_, di, err := decisionInputsOfPack(packDecisionsIn{In: trustWiringIn{Env: in.Env, Clock: in.Clock, Signer: in.Signer, Begin: in.Begin, Facts: in.Facts, Unopenable: in.Unopenable}}, rp, own, router)
		if err != nil {
			t.Fatal(err)
		}
		di.Custody = held.Facts // A2017: a real tenant's GOVERNED stands only on a held key custody
		cfg, missing, err := decisionRecorderConfig(di)
		if err != nil || len(missing) > 0 {
			t.Fatalf("%s: %v, %v", p.ref, err, missing)
		}
		w.of[p.ref] = cfg.HandoffModes
	}
	return w
}

// live sets one capability of the pack to GOVERNED for the tenant, through the control plane's own function.
func (w *packModeWorld) live(t *testing.T, tenant string, pack *trustpack.Pack) string {
	t.Helper()
	descs, _ := pack.DescriptorsV3()
	for _, d := range descs {
		if d.GovernedWrite != nil {
			continue // its cap also needs a qualified connector
		}
		if _, err := w.admin[tenant].Exec(w.ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_synthetic', $2)`, string(d.CapabilityId),
			time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		return string(d.CapabilityId)
	}
	t.Fatal("the pack has no ordinary capability")
	return ""
}

func (w *packModeWorld) mode(t *testing.T, asking, tenant, capability string) modes.Mode {
	t.Helper()
	tx, err := w.trust[tenant].Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(w.ctx) }()
	m, err := w.of[asking].ModeInForce(w.ctx, tx, tenant, capability)
	if err != nil {
		t.Fatalf("asked by %s: %v", asking, err)
	}
	return m
}

func TestAHandoffAboutNothingIsOpenWhicheverPackOfTheTenantIsLive(t *testing.T) {
	w := newPackModeWorld(t)
	first, second := realPacks[0].ref, realPacks[1].ref
	for _, asking := range []string{first, second} {
		if m := w.mode(t, asking, "ten_aa", ""); m != modes.Shadow {
			t.Errorf("asked by %s, nothing is live: %s; want SHADOW", asking, m)
		}
	}
	router, _, _ := packInputsFixture(t)
	id := w.live(t, "ten_aa", router.tenants["ten_aa"].packs[first].Pack)
	for _, asking := range []string{first, second} {
		if m := w.mode(t, asking, "ten_aa", ""); m != modes.Assisted {
			t.Errorf("asked by %s, a capability of %s is live: %s; want ASSISTED", asking, first, m)
		}
	}
	// The mode of a named capability stays that of the asking pack's own registry: another pack's capability is nothing it can act on.
	if m := w.mode(t, second, "ten_aa", id); m != modes.Off {
		t.Errorf("%s asked for a capability of %s: %s; want OFF", second, first, m)
	}
	if m := w.mode(t, second, "ten_bb", ""); m != modes.Shadow {
		t.Errorf("another tenant: %s; want SHADOW", m)
	}
}

// Codex's review of noema#1887: a pack of a version Trust does not decode is routed with no trustpack.Pack. Its mode cannot be established, so a handoff about nothing is refused for its tenant, however
// live the other packs are. A named capability is still its own pack's, and another tenant is not touched.
func TestAHandoffAboutNothingIsRefusedWhenOnePackOfTheTenantCannotBeDecoded(t *testing.T) {
	w := newPackModeWorld(t, routedPack{Ref: "syn.undecoded@1.0.0", Raw: []byte(`{"schema_version":"2.0"}`)})
	first := realPacks[0].ref
	router, _, _ := packInputsFixture(t)
	id := w.live(t, "ten_aa", router.tenants["ten_aa"].packs[first].Pack)
	for _, asking := range []string{first, realPacks[1].ref} {
		tx, err := w.trust["ten_aa"].Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		m, err := w.of[asking].ModeInForce(w.ctx, tx, "ten_aa", "")
		_ = tx.Rollback(w.ctx)
		if err == nil || m != modes.Off {
			t.Errorf("asked by %s, one pack of three cannot be decoded: %s, %v; want OFF and an error", asking, m, err)
		}
	}
	if m := w.mode(t, first, "ten_aa", id); m != modes.Governed {
		t.Errorf("the live capability of %s: %s; want GOVERNED", first, m)
	}
	if m := w.mode(t, first, "ten_bb", ""); m != modes.Shadow {
		t.Errorf("another tenant: %s; want SHADOW", m)
	}
}
