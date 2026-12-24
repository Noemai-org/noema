package main

// TRU-19 (A1141; REQ-TRU-016, REQ-AUD-001, REQ-SEC-004; INV-12, INV-14, INV-16; EC-E16): the composition builds the pack set of each tenant that has bindings, from
// `<NOEMA_PACK_SET_ROOT>/<pack_ref>`, and appends PACK_LOADED for each pack of each set, as the tenant's own Trust login, before the set is used. One core serves `fin`, `acct`
// and `gwsyn` for one tenant. Every pack here is SYNTHETIC: the fintech pack of /packs, copied under each ref (the real `acct` and `gwsyn` packs carry no manifest of their own yet).

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

type packWireWorld struct {
	admin *pgxpool.Pool
	pools map[string]*pgxpool.Pool
}

// newPackWireWorld migrates a database with three tenants and binds, as the owner: ten_aa to fin, acct and gwsyn; ten_bb to fin; ten_cc to nothing.
func newPackWireWorld(t *testing.T) *packWireWorld {
	t.Helper()
	return newPackWireWorldBound(t, nil)
}

// newPackWireWorldBound binds each ref to its own manifest hash; a ref with no entry gets the synthetic fintech manifest's hash, as in newPackWireWorld.
func newPackWireWorldBound(t *testing.T, hashes map[string]string) *packWireWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ten_aa", "ten_bb", "ten_cc"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'T')`, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range [][2]string{{"ten_aa", "fin@1"}, {"ten_aa", "acct@1"}, {"ten_aa", "gwsyn@1"}, {"ten_bb", "fin@1"}} {
		bound := ldManifestHashOf(t, ldVertical(t, b[1]))
		if own, ok := hashes[b[1]]; ok {
			bound = own
		} else if hashes != nil {
			continue // the real manifests bind only the packs they were given: the bench pack is in no real tenant set (A964, A1164)
		}
		if _, err := admin.Exec(ctx, `SELECT bind_tenant_pack($1, $2, $3, 'en-NG')`, b[0], b[1], bound); err != nil {
			t.Fatal(err)
		}
	}
	pools := map[string]*pgxpool.Pool{}
	for _, id := range []string{"ten_aa", "ten_bb", "ten_cc"} {
		pools[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
	}
	return &packWireWorld{admin: admin, pools: pools}
}

func (w *packWireWorld) in(t *testing.T, env Env, signers map[string]chain.Signer) packSetsIn {
	t.Helper()
	return packSetsIn{Env: env, Clock: clock.NewManual(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)), Pools: w.pools, Tenants: []string{"ten_aa", "ten_bb", "ten_cc"},
		Signers: signers, Timeout: 30 * time.Second}
}

func (w *packWireWorld) loaded(t *testing.T, tenant string) []string {
	t.Helper()
	rows, err := w.admin.Query(context.Background(), `SELECT object_ref || ' ' || written_by || ' ' || actor || ' ' || (payload->>'pack_ref') || ' ' || (payload->>'manifest_sha256')
		FROM record_event WHERE tenant_id = $1 AND event_type = 'PACK_LOADED' ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// REQ-TRU-016, REQ-AUD-001, REQ-SEC-004: one core serves fin, acct and gwsyn for one tenant. The tenant's set holds the three packs, each read only through its own ref; PACK_LOADED is on
// that tenant's Record once for each, written by core-trust, with the ref and the hash of the manifest that was loaded; another tenant gets its own set and its own events; a tenant with no
// binding has no set and no event.
func TestOneCoreServesFinAcctAndGwsynForOneTenantAndRecordsPackLoadedForEach(t *testing.T) {
	w := newPackWireWorld(t)
	root := ldRoot(t, "fin@1", "acct@1", "gwsyn@1")
	signers := recordsig.For(t, w.admin, "packsets", nil, "core-trust")
	sets, err := buildPackSets(context.Background(), w.in(t, ldEnv(root), signers))
	if err != nil {
		t.Fatal(err)
	}
	a := sets["ten_aa"]
	if got := a.Refs(); !reflect.DeepEqual(got, []string{"acct@1", "fin@1", "gwsyn@1"}) {
		t.Fatalf("ten_aa refs %v", got)
	}
	for _, ref := range []string{"fin@1", "acct@1", "gwsyn@1"} {
		want := ldPackFile(t, ref)
		if got, ok := a.Member(ref, "pack"); !ok || string(got) != string(want) {
			t.Errorf("%s: the pack member is not the verified file's bytes (found %v)", ref, ok)
		}
	}
	if _, ok := a.Member("other@1", "pack"); ok {
		t.Error("a ref that is not bound gave a member")
	}
	if got := sets["ten_bb"].Refs(); !reflect.DeepEqual(got, []string{"fin@1"}) {
		t.Errorf("ten_bb refs %v", got)
	}
	if _, ok := sets["ten_cc"]; ok {
		t.Error("a tenant with no binding has a set")
	}
	wantEvents := []string{
		"pack_acct_v1 core-trust core-trust acct@1 " + ldManifestHashOf(t, "acct"), "pack_fin_v1 core-trust core-trust fin@1 " + ldManifestHashOf(t, "fin"),
		"pack_gwsyn_v1 core-trust core-trust gwsyn@1 " + ldManifestHashOf(t, "gwsyn"),
	}
	if got := w.loaded(t, "ten_aa"); !reflect.DeepEqual(got, wantEvents) {
		t.Errorf("ten_aa PACK_LOADED %v; want %v", got, wantEvents)
	}
	if got := w.loaded(t, "ten_bb"); len(got) != 1 || !strings.HasPrefix(got[0], "pack_fin_v1 ") {
		t.Errorf("ten_bb PACK_LOADED %v", got)
	}
	if got := w.loaded(t, "ten_cc"); len(got) != 0 {
		t.Errorf("ten_cc PACK_LOADED %v", got)
	}
}

// EC-E16, INV-16: when PACK_LOADED cannot be appended (the identity has no signing key), no set is built and no event is written; the same when one pack does not verify.
func TestNoSetIsBuiltWhenPackLoadedCannotBeAppendedOrAPackDoesNotVerify(t *testing.T) {
	w := newPackWireWorld(t)
	root := ldRoot(t, "fin@1", "acct@1", "gwsyn@1")
	if sets, err := buildPackSets(context.Background(), w.in(t, ldEnv(root), map[string]chain.Signer{})); err == nil || len(sets) != 0 {
		t.Fatalf("no signer: sets %v, err %v", sets, err)
	}
	if err := os.WriteFile(root+"/acct@1/acct_v1.json", []byte(`{"tampered":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	signers := recordsig.For(t, w.admin, "packsets2", nil, "core-trust")
	if sets, err := buildPackSets(context.Background(), w.in(t, ldEnv(root), signers)); err == nil || len(sets) != 0 {
		t.Fatalf("a tampered pack: sets %v, err %v", sets, err)
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if got := w.loaded(t, tenant); len(got) != 0 {
			t.Errorf("%s: PACK_LOADED %v after a refused build", tenant, got)
		}
	}
}

// AGENT-16: with no NOEMA_PACK_SET_ROOT there is no set and nothing is written (the named gap); with a root and a missing setting the composition stops and names it.
func TestWithNoPackSetRootThereAreNoSetsAndAMissingSettingStopsTheComposition(t *testing.T) {
	w := newPackWireWorld(t)
	signers := recordsig.For(t, w.admin, "packsets3", nil, "core-trust")
	none := Env{Getenv: envMap{}.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	if sets, err := buildPackSets(context.Background(), w.in(t, none, signers)); err != nil || len(sets) != 0 {
		t.Fatalf("no root: sets %v, err %v", sets, err)
	}
	partial := Env{Getenv: envMap{EnvPackSetRoot: "/x"}.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	if _, err := buildPackSets(context.Background(), w.in(t, partial, signers)); err == nil || !strings.Contains(err.Error(), EnvPackManifest) || strings.Contains(err.Error(), "/x") {
		t.Fatalf("root only: %v", err)
	}
	if got := w.loaded(t, "ten_aa"); len(got) != 0 {
		t.Errorf("PACK_LOADED %v with no set built", got)
	}
}

// AGENT-16, EC-E16: the Trust wiring builds no pack set without the root (the field is empty and nothing is asked of the other settings); with a root and no signing settings it stops and names
// the missing setting, because PACK_LOADED could not be written and no set is used before it is.
func TestTheTrustWiringBuildsPackSetsOnlyWithTheRootAndStopsWithoutSigningSettings(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	w, err := wireTrustInputs(trustWiringIn{Env: Env{Getenv: envMap{}.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, Clock: clk})
	if err != nil || len(w.PackSets) != 0 {
		t.Fatalf("no root: sets %v, err %v", w.PackSets, err)
	}
	root := ldRoot(t, "fin@1")
	_, err = wireTrustInputs(trustWiringIn{Env: ldEnv(root), Clock: clk, Tenants: []string{"ten_aa"}})
	if err == nil || !strings.Contains(err.Error(), EnvTrustKeyDir) || strings.Contains(err.Error(), root) {
		t.Fatalf("root without signing settings: %v", err)
	}
}

// ldBenchSourceOf finds the benchmark-only pack's committed manifest by the pack's own folder, `packs/<dir>/gwsyn/manifest.v1.json`: this is the one test file of the core that may name the
// pack (A964, A1164), and the core's code never names the directory that holds it (REQ-TST-006), so the directory is found, not written.
func ldBenchSourceOf(vertical string) (ldSource, bool) {
	if vertical != "gwsyn" {
		return ldSource{}, false
	}
	found, err := filepath.Glob(filepath.Join(psrcPacks(), "*", vertical, "manifest.v1.json"))
	if err != nil || len(found) != 1 {
		return ldSource{}, false
	}
	return ldSource{base: filepath.Base(filepath.Dir(filepath.Dir(found[0]))), manifest: vertical + "/manifest.v1.json"}, true
}

// ldPackFile is the committed pack file of a test ref, read from its own pack directory.
func ldPackFile(t *testing.T, ref string) []byte {
	t.Helper()
	name := map[string]string{"fin": "fintech_v1.json", "acct": "acct_v1.json", "gwsyn": "gwsyn_v1.json"}[ldVertical(t, ref)]
	src, _ := ldSourceOf(ldVertical(t, ref))
	b, err := os.ReadFile(filepath.Join(psrcPacks(), src.base, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A1201, INV-16: fin, acct and gwsyn each load under their own ref, and what comes back is that pack's own verified pack file and the hash of its own manifest.
func TestEachPackLoadsUnderItsOwnRefWithItsOwnManifest(t *testing.T) {
	l, err := newDirPackLoader(ldEnv(ldRoot(t, "fin@1", "acct@1", "gwsyn@1")))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"fin@1", "acct@1", "gwsyn@1"} {
		v, err := l.Load(ref)
		if err != nil {
			t.Errorf("%s: %v", ref, err)
			continue
		}
		want := ldPackFile(t, ref)
		if v.Ref != ref || v.ManifestSHA256 != ldManifestHashOf(t, ldVertical(t, ref)) || string(v.Members["pack"]) != string(want) {
			t.Errorf("%s: ref %q, hash %q, the pack member is its own file: %v", ref, v.Ref, v.ManifestSHA256, string(v.Members["pack"]) == string(want))
		}
	}
}
