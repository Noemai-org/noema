package main

// TRU-19 (N16; REQ-TRU-016, REQ-TRU-013, REQ-OPS-003; INV-14, INV-16; AGENT-13, AGENT-16): the per-ref manifest loader of the tenant pack set. It loads a bound pack from
// `<root>/<pack_ref>` through its manifest (platform/packload) and returns what it verified, with the SHA-256 of the manifest it read, so that trust/packset can check it against the binding.
// One pack that does not verify, a ref that is not plain, a manifest whose id is not the one its ref names (A1201) and a missing setting each give no pack. Every pack and value is SYNTHETIC
// (the fin, acct and gwsyn packs under /packs, each loaded under its own ref).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// ldManifestHash is the hash a binding of the fin pack names.
func ldManifestHash(t *testing.T) string { t.Helper(); return ldManifestHashOf(t, "fin") }

// ldSources is where each vertical's real, committed pack lives under /packs: the base its manifest's paths are relative to, and the manifest. Every one is SYNTHETIC (A1201: each ref is
// loaded from its own pack, so the id its manifest names is the one its binding names).
var ldSources = map[string]struct{ base, manifest string }{
	"fin":   {"", "fintech/manifest.v1.json"},
	"acct":  {"", "acct/manifest.v1.json"},
	"gwsyn": {"benchmark", "gwsyn/manifest.v1.json"},
}

// ldVertical is the vertical a test ref names.
func ldVertical(t *testing.T, ref string) string {
	t.Helper()
	v, _, ok := strings.Cut(ref, "@")
	if _, known := ldSources[v]; !ok || !known {
		t.Fatalf("no synthetic pack for the ref %q", ref)
	}
	return v
}

// ldManifestHashOf is the hash a binding of this vertical names: the SHA-256 of its committed manifest bytes.
func ldManifestHashOf(t *testing.T, vertical string) string {
	t.Helper()
	src := ldSources[vertical]
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), src.base, filepath.FromSlash(src.manifest)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ldCopyOf copies a vertical's committed manifest and every file it lists into a fresh directory, the manifest at the one path the pack set reads (NOEMA_PACK_MANIFEST).
func ldCopyOf(t *testing.T, vertical string) string {
	t.Helper()
	src := ldSources[vertical]
	base := filepath.Join(psrcPacks(), src.base)
	raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(src.manifest)))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	put := func(rel string, b []byte) {
		p := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(psrcManifest, raw)
	for _, f := range m.Files {
		b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		put(f.Path, b)
	}
	return dst
}

// ldRoot puts each ref's own synthetic pack under that ref.
func ldRoot(t *testing.T, refs ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, ref := range refs {
		if err := os.Rename(ldCopyOf(t, ldVertical(t, ref)), filepath.Join(root, ref)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func ldEnv(root string) Env {
	e := envMap{EnvPackSetRoot: root, EnvPackManifest: psrcManifest, EnvPackMaxBytes: "1048576"}
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

// REQ-TRU-016, INV-16: a pack is loaded by its ref, and what comes back names the ref, the hash of the manifest that was read and the verified bytes of the pack file.
func TestAPackIsLoadedByItsRefAndCarriesTheHashOfItsManifest(t *testing.T) {
	l, err := newDirPackLoader(ldEnv(ldRoot(t, "fin@1")))
	if err != nil {
		t.Fatal(err)
	}
	v, err := l.Load("fin@1")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Ref != "fin@1" || v.ManifestSHA256 != ldManifestHash(t) || string(v.Members["pack"]) != string(want) {
		t.Fatalf("ref %q, hash %q, pack member is the verified bytes: %v", v.Ref, v.ManifestSHA256, string(v.Members["pack"]) == string(want))
	}
}

// REQ-TRU-016: two packs bound to one tenant load into one set, each read only through its own ref, and PACK_LOADED is named for each in the set's order.
func TestTwoPacksLoadedFromTheirRefsResolveIntoOneSet(t *testing.T) {
	h := ldManifestHash(t)
	l, err := newDirPackLoader(ldEnv(ldRoot(t, "fin@1", "acct@1")))
	if err != nil {
		t.Fatal(err)
	}
	b := &fakePackBindings{byTenant: map[string][]packset.Binding{"ten_aa": {{Ref: "fin@1", ManifestSHA256: h}, {Ref: "acct@1", ManifestSHA256: ldManifestHashOf(t, "acct")}}}}
	rec := &fakePackRecorder{}
	set, err := composePackSet(context.Background(), "ten_aa", b, l, rec)
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Refs(); !reflect.DeepEqual(got, []string{"acct@1", "fin@1"}) {
		t.Fatalf("refs %v", got)
	}
	if _, ok := set.Member("fin@2", "pack"); ok {
		t.Error("a ref that is not bound gave a member")
	}
	if len(rec.got) != 2 {
		t.Errorf("PACK_LOADED recorded for %v", rec.got)
	}
}

// INV-16: a binding whose hash is not the hash of the manifest that was loaded fails the whole set, and nothing is recorded.
func TestABindingWhoseHashIsNotTheLoadedManifestsGivesNoSet(t *testing.T) {
	h := ldManifestHash(t)
	l, err := newDirPackLoader(ldEnv(ldRoot(t, "fin@1", "acct@1")))
	if err != nil {
		t.Fatal(err)
	}
	b := &fakePackBindings{byTenant: map[string][]packset.Binding{"ten_aa": {{Ref: "fin@1", ManifestSHA256: h}, {Ref: "acct@1", ManifestSHA256: "sha256:" + strings.Repeat("0", 64)}}}}
	rec := &fakePackRecorder{}
	set, err := composePackSet(context.Background(), "ten_aa", b, l, rec)
	if !errors.Is(err, packset.ErrUnverified) || len(set.Refs()) != 0 || len(rec.got) != 0 {
		t.Fatalf("refs %v, recorded %v, err %v; want no set, nothing recorded and ErrUnverified", set.Refs(), rec.got, err)
	}
}

// REQ-OPS-003, AGENT-13: a pack that does not verify against its manifest is refused, and the error names neither the root nor a path.
func TestAPackThatDoesNotVerifyIsRefusedAndTheErrorNamesNoPath(t *testing.T) {
	root := ldRoot(t, "fin@1")
	if err := os.WriteFile(filepath.Join(root, "fin@1", "fintech_v1.json"), []byte(`{"tampered":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := newDirPackLoader(ldEnv(root))
	if err != nil {
		t.Fatal(err)
	}
	v, err := l.Load("fin@1")
	if !errors.Is(err, packload.ErrHash) || v.Members != nil {
		t.Fatalf("members %v, err %v; want no pack and ErrHash", v.Members, err)
	}
	if strings.Contains(err.Error(), root) {
		t.Errorf("the error names the root: %v", err)
	}
}

// AGENT-13: a ref that is not a plain `<vertical>@<version>` is refused before any path is formed from it.
func TestARefThatIsNotAPlainRefIsNeverUsedAsAPath(t *testing.T) {
	l, err := newDirPackLoader(ldEnv(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"../fin@1", "fin@1/..", "fin@1\x00", "FIN@1", "fin@01", "", "/etc"} {
		if v, err := l.Load(ref); !errors.Is(err, packset.ErrMalformed) || v.Members != nil {
			t.Errorf("%q: members %v, err %v; want ErrMalformed", ref, v.Members, err)
		}
	}
}

// AGENT-16: with no root the loader is a named gap; with a root and some other settings missing, the gap names the others and no value; the single pack's directory setting is no stand-in.
func TestThePackSetSettingsAreAGapWhenMissingAndNameWhatIsMissing(t *testing.T) {
	get := func(m envMap) Env { return Env{Getenv: m.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir} }
	if _, err := newDirPackLoader(get(envMap{EnvPackDir: "/x"})); !errors.Is(err, errPackSetNotConfigured) {
		t.Fatalf("no root: %v", err)
	}
	_, err := newDirPackLoader(get(envMap{EnvPackSetRoot: "/x"}))
	if !errors.Is(err, errPackSetNotConfigured) || !strings.Contains(err.Error(), EnvPackManifest) || !strings.Contains(err.Error(), EnvPackMaxBytes) || strings.Contains(err.Error(), "/x") {
		t.Fatalf("root only: %v", err)
	}
}

// A1201, INV-16: fin, acct and gwsyn each load under their own ref, and what comes back is that pack's own verified pack file and the hash of its own manifest.
func TestEachPackLoadsUnderItsOwnRefWithItsOwnManifest(t *testing.T) {
	l, err := newDirPackLoader(ldEnv(ldRoot(t, "fin@1", "acct@1", "gwsyn@1")))
	if err != nil {
		t.Fatal(err)
	}
	for ref, packFile := range map[string]string{"fin@1": "fintech_v1.json", "acct@1": "acct_v1.json", "gwsyn@1": "benchmark/gwsyn_v1.json"} {
		v, err := l.Load(ref)
		if err != nil {
			t.Errorf("%s: %v", ref, err)
			continue
		}
		want, err := os.ReadFile(filepath.Join(psrcPacks(), filepath.FromSlash(packFile)))
		if err != nil {
			t.Fatal(err)
		}
		if v.Ref != ref || v.ManifestSHA256 != ldManifestHashOf(t, ldVertical(t, ref)) || string(v.Members["pack"]) != string(want) {
			t.Errorf("%s: ref %q, hash %q, the pack member is its own file: %v", ref, v.Ref, v.ManifestSHA256, string(v.Members["pack"]) == string(want))
		}
	}
}

// A1201, INV-16: a pack that verifies against its manifest but whose manifest names another pack than the ref is refused: the fin pack placed under acct@1 gives no pack, and the error is the
// manifest-id refusal, naming neither the root nor either id.
func TestAPackWhoseManifestIdIsNotTheOneItsRefNamesIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.Rename(ldCopyOf(t, "fin"), filepath.Join(root, "acct@1")); err != nil {
		t.Fatal(err)
	}
	l, err := newDirPackLoader(ldEnv(root))
	if err != nil {
		t.Fatal(err)
	}
	v, err := l.Load("acct@1")
	if !errors.Is(err, packload.ErrManifestID) || v.Members != nil || v.ManifestSHA256 != "" {
		t.Fatalf("members %v, hash %q, err %v; want no pack and ErrManifestID", v.Members, v.ManifestSHA256, err)
	}
	for _, s := range []string{root, "fin.manifest", "acct.manifest"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("the error names %q: %v", s, err)
		}
	}
}
