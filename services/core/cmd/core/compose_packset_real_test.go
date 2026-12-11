package main

// TRU-19 (A1180, A1187(2); N16; REQ-TRU-016, REQ-AUD-001, REQ-SEC-004; INV-12, INV-14, INV-16; EC-E16): one core serves the REAL fin, acct (PCK-09) and gwsyn (BEN-35) packs for one tenant, each
// loaded through its own manifest, located by NOEMA_PACK_SET_MANIFESTS inside its own mount `<NOEMA_PACK_SET_ROOT>/<ref>`, each bound to the hash of its own manifest. The packs are the files on
// main under /packs; the tenant, the logins and the Record are SYNTHETIC. gwsyn's files are relative to /packs/benchmark, the others' to /packs: a mount is each pack's own directory.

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

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

type realPack struct{ ref, dir, manifest string } // dir is under /packs ("*": the one directory that holds the manifest); manifest is relative to it

// packDir resolves a realPack.dir, finding the one directory under /packs that holds the manifest when it is "*".
func packDir(t *testing.T, rp realPack) string {
	t.Helper()
	if rp.dir != "*" {
		return filepath.Join(psrcPacks(), rp.dir)
	}
	found, err := filepath.Glob(filepath.Join(psrcPacks(), "*", filepath.FromSlash(rp.manifest)))
	if err != nil || len(found) != 1 {
		t.Fatalf("the manifest %s is not in exactly one directory under /packs: %v %v", rp.manifest, found, err)
	}
	return filepath.Clean(strings.TrimSuffix(found[0], filepath.FromSlash(rp.manifest)))
}

var realPacks = []realPack{
	{"fin@1", "", "fintech/manifest.v1.json"},
	{"acct@1", "", "acct/manifest.v1.json"},
	{"gwsyn@1", "*", "gwsyn/manifest.v1.json"},
}

// realPackRoot copies each pack's manifest and the files it lists, as they are on main, to `<root>/<ref>`, and returns the root, the NOEMA_PACK_SET_MANIFESTS value and each ref's manifest hash.
func realPackRoot(t *testing.T) (root, manifests string, hashes map[string]string) {
	t.Helper()
	root, hashes = t.TempDir(), map[string]string{}
	var entries []string
	for _, rp := range realPacks {
		src := packDir(t, rp)
		raw, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rp.manifest)))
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
		rels := []string{rp.manifest}
		for _, f := range m.Files {
			rels = append(rels, f.Path)
		}
		for _, rel := range rels {
			b, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(root, rp.ref, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		sum := sha256.Sum256(raw)
		hashes[rp.ref] = "sha256:" + hex.EncodeToString(sum[:])
		entries = append(entries, rp.ref+"="+rp.manifest)
	}
	return root, strings.Join(entries, " "), hashes
}

// The real manifests load, each under its own hash, into one set that the router reads without ambiguity: the fin pack answers its capability, the acct pack (pack.v2) is refused by the Trust
// ports that cannot decode it, and no pack answers for another's. No database is needed.
func TestTheRealFinAcctAndGwsynPacksLoadThroughTheirOwnManifestsIntoOneRoutableSet(t *testing.T) {
	root, manifests, hashes := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	var bindings []packset.Binding
	var verified []packset.Verified
	for _, rp := range realPacks {
		v, err := l.Load(rp.ref)
		if err != nil || v.ManifestSHA256 != hashes[rp.ref] {
			t.Fatalf("%s: %v (hash %s, want %s)", rp.ref, err, v.ManifestSHA256, hashes[rp.ref])
		}
		bindings = append(bindings, packset.Binding{Ref: rp.ref, ManifestSHA256: hashes[rp.ref]})
		verified = append(verified, v)
	}
	set, err := packset.Resolve(bindings, verified)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": set})
	if err != nil {
		t.Fatalf("the three real packs of one tenant: %v; want no ambiguity", err)
	}
	for capability, ref := range map[string]string{routeFinCap: "fin@1", routeAcctCap: "acct@1"} {
		if rp, err := r.PackOfCapability("ten_aa", capability); err != nil || rp.Ref != ref {
			t.Errorf("%s: routed to %q, %v; want %q", capability, rp.Ref, err, ref)
		}
	}
	if _, err := r.PackOfCapability("ten_bb", routeFinCap); !errors.Is(err, errPackRouteUnknown) {
		t.Errorf("a tenant with no set: %v; want errPackRouteUnknown", err)
	}
}

// REQ-TRU-016, REQ-AUD-001, REQ-SEC-004: the same world with the database. Each pack is bound to the hash of its OWN manifest; PACK_LOADED names each ref with its own hash; each ref's `pack` member
// is its own file's bytes, not another's; a manifest whose hash is not the binding gives no set.
func TestOneCoreServesTheRealFinAcctAndGwsynForOneTenantAndRecordsPackLoadedForEach(t *testing.T) {
	root, manifests, hashes := realPackRoot(t)
	w := newPackWireWorldBound(t, hashes)
	signers := recordsig.For(t, w.admin, "packsets", nil, "core-trust")
	sets, err := buildPackSets(context.Background(), w.in(t, mapEnv(root, manifests), signers))
	if err != nil {
		t.Fatal(err)
	}
	a := sets["ten_aa"]
	if got := a.Refs(); !reflect.DeepEqual(got, []string{"acct@1", "fin@1", "gwsyn@1"}) {
		t.Fatalf("ten_aa refs %v", got)
	}
	for ref, file := range map[string]string{"fin@1": "fintech_v1.json", "acct@1": "acct_v1.json", "gwsyn@1": "*/gwsyn_v1.json"} {
		path := filepath.Join(psrcPacks(), filepath.FromSlash(file))
		if found, _ := filepath.Glob(path); len(found) == 1 {
			path = found[0]
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := a.Member(ref, "pack"); !ok || string(got) != string(want) {
			t.Errorf("%s: the pack member is not its own file's bytes (found %v)", ref, ok)
		}
	}
	wantEvents := []string{
		"pack_acct_v1 core-trust core-trust acct@1 " + hashes["acct@1"], "pack_fin_v1 core-trust core-trust fin@1 " + hashes["fin@1"], "pack_gwsyn_v1 core-trust core-trust gwsyn@1 " + hashes["gwsyn@1"],
	}
	if got := w.loaded(t, "ten_aa"); !reflect.DeepEqual(got, wantEvents) {
		t.Errorf("ten_aa PACK_LOADED %v; want %v", got, wantEvents)
	}
	if got := sets["ten_bb"].Refs(); !reflect.DeepEqual(got, []string{"fin@1"}) {
		t.Errorf("ten_bb refs %v", got)
	}
	if _, ok := sets["ten_cc"]; ok {
		t.Error("a tenant with no binding has a set")
	}
}

// A1174: the loader reads each pack's declared locales (understanding.locales) from the verified pack, and a pack that declares none gives none.
func TestTheLoaderReadsTheLocalesEachRealPackDeclares(t *testing.T) { // REQ-TRU-016, REQ-CTX
	root, manifests, _ := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"fin@1": {"en-NG", "pcm", "yo", "ha", "ig"}, "acct@1": {"en-NG"}, "gwsyn@1": nil}
	for ref, locales := range want {
		v, err := l.Load(ref)
		if err != nil || !reflect.DeepEqual(v.Locales, locales) {
			t.Errorf("%s: locales %v, %v; want %v", ref, v.Locales, err, locales)
		}
	}
}
