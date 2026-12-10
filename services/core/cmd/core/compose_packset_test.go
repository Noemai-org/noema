package main

// TRU-19 (N16; REQ-TRU-016, REQ-TRU-013, REQ-SEC-004, REQ-OPS-003; INV-14, INV-16, AGENT-13, AGENT-16): the tenant pack-set loader. It reads the tenant's bindings as the tenant's own Trust
// login, loads each bound pack from `<root>/<pack_ref>` through its manifest (platform/packload), checks that the manifest it loaded is the one the binding names, and returns the set or no
// set: one pack that does not verify fails the whole load. Every pack and value is SYNTHETIC (the fintech pack under /packs is synthetic, loaded twice under two refs).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func psetManifestHash(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), filepath.FromSlash(psrcManifest)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// psetRoot puts one copy of the synthetic pack under each ref.
func psetRoot(t *testing.T, refs ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, ref := range refs {
		if err := os.Rename(psrcCopy(t), filepath.Join(root, ref)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func psetEnv(root string) Env {
	e := envMap{EnvPackSetRoot: root, EnvPackManifest: psrcManifest, EnvPackMaxBytes: "1048576"}
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

func psetBindings(bs ...packset.Binding) PackBindings {
	return func(context.Context, string) ([]packset.Binding, error) { return bs, nil }
}

// REQ-TRU-016: two packs bound to one tenant load into one set, each read only through its own ref.
func TestTwoBoundPacksLoadIntoOneSetEachKeyedByItsRef(t *testing.T) {
	h := psetManifestHash(t)
	set, err := loadTenantPackSet(context.Background(), psetEnv(psetRoot(t, "fin@1", "acct@1")), "ten_a",
		psetBindings(packset.Binding{Ref: "fin@1", ManifestSHA256: h}, packset.Binding{Ref: "acct@1", ManifestSHA256: h}))
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Refs(); !reflect.DeepEqual(got, []string{"acct@1", "fin@1"}) {
		t.Fatalf("refs %v", got)
	}
	want, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"fin@1", "acct@1"} {
		if got, ok := set.Member(ref, "pack"); !ok || string(got) != string(want) {
			t.Errorf("%s: the pack member is not the verified file's bytes (found %v)", ref, ok)
		}
	}
	if _, ok := set.Member("fin@2", "pack"); ok {
		t.Error("a ref that is not bound gave a member")
	}
	for _, l := range set.Loaded() {
		if l.ManifestSHA256 != h {
			t.Errorf("%s: loaded hash %q", l.Ref, l.ManifestSHA256)
		}
	}
}

// INV-16: a binding whose hash is not the hash of the manifest that was loaded fails the whole set, and no pack of it is served.
func TestABindingWhoseHashIsNotTheLoadedManifestsFailsTheWholeSet(t *testing.T) {
	h := psetManifestHash(t)
	other := "sha256:" + strings.Repeat("0", 64)
	set, err := loadTenantPackSet(context.Background(), psetEnv(psetRoot(t, "fin@1", "acct@1")), "ten_a",
		psetBindings(packset.Binding{Ref: "fin@1", ManifestSHA256: h}, packset.Binding{Ref: "acct@1", ManifestSHA256: other}))
	if !errors.Is(err, packset.ErrUnverified) || len(set.Refs()) != 0 {
		t.Fatalf("refs %v, err %v; want no set and ErrUnverified", set.Refs(), err)
	}
}

// REQ-OPS-003: one pack that does not verify against its manifest fails the whole load, and the error carries no path.
func TestAPackThatDoesNotVerifyFailsTheWholeSetAndTheErrorNamesNoPath(t *testing.T) {
	h := psetManifestHash(t)
	root := psetRoot(t, "fin@1", "acct@1")
	if err := os.WriteFile(filepath.Join(root, "acct@1", "fintech_v1.json"), []byte(`{"tampered":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := loadTenantPackSet(context.Background(), psetEnv(root), "ten_a",
		psetBindings(packset.Binding{Ref: "fin@1", ManifestSHA256: h}, packset.Binding{Ref: "acct@1", ManifestSHA256: h}))
	if !errors.Is(err, packload.ErrHash) || len(set.Refs()) != 0 {
		t.Fatalf("refs %v, err %v; want no set and ErrHash", set.Refs(), err)
	}
	if strings.Contains(err.Error(), root) {
		t.Errorf("the error names the root: %v", err)
	}
}

// AGENT-13: a ref that is not a plain `<vertical>@<version>` is refused before any path is formed from it.
func TestARefThatIsNotAPlainRefIsNeverUsedAsAPath(t *testing.T) {
	h := psetManifestHash(t)
	for _, ref := range []string{"../fin@1", "fin@1/..", "fin@1\x00", "FIN@1", "fin@01", ""} {
		set, err := loadTenantPackSet(context.Background(), psetEnv(t.TempDir()), "ten_a", psetBindings(packset.Binding{Ref: ref, ManifestSHA256: h}))
		if !errors.Is(err, packset.ErrMalformed) || len(set.Refs()) != 0 {
			t.Errorf("%q: refs %v, err %v; want ErrMalformed", ref, set.Refs(), err)
		}
	}
}

// REQ-TRU-016: a tenant with no binding has no set, and nothing stands in for it.
func TestATenantWithNoBindingHasNoSet(t *testing.T) {
	set, err := loadTenantPackSet(context.Background(), psetEnv(t.TempDir()), "ten_a", psetBindings())
	if !errors.Is(err, packset.ErrEmpty) || len(set.Refs()) != 0 {
		t.Fatalf("refs %v, err %v; want ErrEmpty", set.Refs(), err)
	}
}

// AGENT-16: with none of the settings the set is a named gap; with some, the gap names the others; the single pack's directory setting is not a stand-in for the root.
func TestThePackSetSettingsAreAGapWhenMissingAndNameWhatIsMissing(t *testing.T) {
	get := func(m envMap) Env { return Env{Getenv: m.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir} }
	_, err := loadTenantPackSet(context.Background(), get(envMap{EnvPackDir: "/x"}), "ten_a", psetBindings())
	if !errors.Is(err, errPackSetNotConfigured) {
		t.Fatalf("no root: %v", err)
	}
	_, err = loadTenantPackSet(context.Background(), get(envMap{EnvPackSetRoot: "/x"}), "ten_a", psetBindings())
	if !errors.Is(err, errPackSetNotConfigured) || !strings.Contains(err.Error(), EnvPackManifest) || !strings.Contains(err.Error(), EnvPackMaxBytes) || strings.Contains(err.Error(), "/x") {
		t.Fatalf("root only: %v", err)
	}
}

// REQ-TRU-016, REQ-SEC-004: the bindings are read as the tenant's own Trust login (the database filters on the login's tenant, never on an argument), and a tenant with no login reads none.
func TestTheBindingsAreReadAsTheTenantsOwnTrustLoginAndNoOtherTenants(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	h := psetManifestHash(t)
	for _, b := range [][2]string{{"ten_a", "fin@1"}, {"ten_a", "acct@1"}, {"ten_b", "fin@1"}} {
		if _, err := admin.Exec(ctx, `SELECT bind_tenant_pack($1, $2, $3)`, b[0], b[1], h); err != nil {
			t.Fatal(err)
		}
	}
	read := trustPackBindings(map[string]*pgxpool.Pool{"ten_a": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"), "ten_b": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b")}, 5*time.Second)
	got, err := read(ctx, "ten_a")
	want := []packset.Binding{{Ref: "acct@1", ManifestSHA256: h}, {Ref: "fin@1", ManifestSHA256: h}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ten_a: %v, %v; want %v", got, err, want)
	}
	if got, err := read(ctx, "ten_b"); err != nil || len(got) != 1 || got[0].Ref != "fin@1" {
		t.Fatalf("ten_b: %v, %v", got, err)
	}
	if _, err := read(ctx, "ten_zz"); err == nil {
		t.Fatal("a tenant with no login read bindings")
	}
}
