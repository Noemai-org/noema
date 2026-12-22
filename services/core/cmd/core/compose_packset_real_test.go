package main

// TRU-19 (A1180, A1187(2); N16; REQ-TRU-016, REQ-AUD-001, REQ-SEC-004; INV-12, INV-14, INV-16; EC-E16): one core serves the REAL fin and acct (PCK-09) packs for one tenant, each
// loaded through its own manifest, located by NOEMA_PACK_SET_MANIFESTS inside its own mount `<NOEMA_PACK_SET_ROOT>/<ref>`, each bound to the hash of its own manifest. The packs are the files on
// main under /packs; the tenant, the logins and the Record are SYNTHETIC. The bench pack is in no tenant's pack set and no file here names it (A964, A1164; CONFLICT on noema#1501): its loader coverage is compose_packset_wire_test.go's.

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

// realPack is a ref; the folder of its pack and the path of its manifest come from ldSources, the one place that says where each real pack's manifest is (a rename of a manifest changes that one table).
type realPack struct{ ref, dir, manifest string }

var realPacks = []realPack{{ref: "fin@1"}, {ref: "acct@1"}}

// realPackRoot copies each pack's manifest and the files it lists, as they are on main, to `<root>/<ref>`, and returns the root, the NOEMA_PACK_SET_MANIFESTS value and each ref's manifest hash.
func realPackRoot(t *testing.T) (root, manifests string, hashes map[string]string) {
	t.Helper()
	root, hashes = t.TempDir(), map[string]string{}
	var entries []string
	for _, rp := range realPacks {
		found, _ := ldSourceOf(ldVertical(t, rp.ref))
		rp.dir, rp.manifest = found.base, found.manifest
		src := filepath.Join(psrcPacks(), rp.dir)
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
func TestTheRealFinAndAcctPacksLoadThroughTheirOwnManifestsIntoOneRoutableSet(t *testing.T) {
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

// A1401 (GW1; REQ-CAP-006, REQ-TRU-014): the pack the router keeps for a ref carries the limits files its set holds. The decisions built per pack read the magnitude parameter and the unit,
// and the confirmation ceiling, from the pack's limits; a routed pack that kept none gave its plan steps no magnitude and the governed gate escalated. SYNTHETIC packs.
func TestTheRoutedPackKeepsTheLimitsFilesItsSetHolds(t *testing.T) {
	root, manifests, hashes := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	var bindings []packset.Binding
	var verified []packset.Verified
	for _, rp := range realPacks {
		v, err := l.Load(rp.ref)
		if err != nil {
			t.Fatal(err)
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
		t.Fatal(err)
	}
	kept := 0
	for ref, rp := range r.tenants["ten_aa"].packs {
		if rp.Pack == nil {
			continue
		}
		want := 0
		for _, name := range set.MemberNames(ref) {
			if strings.HasPrefix(name, "limits:") {
				want++
			}
		}
		if want == 0 || len(rp.Pack.LimitsFiles()) != want {
			t.Errorf("%s: the routed pack keeps %d limits files, its set holds %d", ref, len(rp.Pack.LimitsFiles()), want)
		}
		kept++
	}
	if kept == 0 {
		t.Fatal("no routed pack was checked")
	}
}

// REQ-TRU-016, REQ-AUD-001, REQ-SEC-004: the same world with the database. Each pack is bound to the hash of its OWN manifest; PACK_LOADED names each ref with its own hash; each ref's `pack` member
// is its own file's bytes, not another's; a manifest whose hash is not the binding gives no set.
func TestOneCoreServesTheRealFinAndAcctForOneTenantAndRecordsPackLoadedForEach(t *testing.T) {
	root, manifests, hashes := realPackRoot(t)
	w := newPackWireWorldBound(t, hashes)
	signers := recordsig.For(t, w.admin, "packsets", nil, "core-trust")
	sets, err := buildPackSets(context.Background(), w.in(t, mapEnv(root, manifests), signers))
	if err != nil {
		t.Fatal(err)
	}
	a := sets["ten_aa"]
	if got := a.Refs(); !reflect.DeepEqual(got, []string{"acct@1", "fin@1"}) {
		t.Fatalf("ten_aa refs %v", got)
	}
	for ref, file := range map[string]string{"fin@1": "fintech_v1.json", "acct@1": "acct_v1.json"} {
		want, err := os.ReadFile(filepath.Join(psrcPacks(), filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := a.Member(ref, "pack"); !ok || string(got) != string(want) {
			t.Errorf("%s: the pack member is not its own file's bytes (found %v)", ref, ok)
		}
	}
	wantEvents := []string{
		"pack_acct_v1 core-trust core-trust acct@1 " + hashes["acct@1"], "pack_fin_v1 core-trust core-trust fin@1 " + hashes["fin@1"],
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
	want := map[string][]string{"fin@1": {"en-NG", "pcm", "yo", "ha", "ig"}, "acct@1": {"en-NG"}}
	for ref, locales := range want {
		v, err := l.Load(ref)
		if err != nil || !reflect.DeepEqual(v.Locales, locales) {
			t.Errorf("%s: locales %v, %v; want %v", ref, v.Locales, err, locales)
		}
	}
}
