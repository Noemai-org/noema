package main

// TRU-19 (A1180, A1187(2); N16; REQ-TRU-016, REQ-TRU-013, REQ-OPS-003; INV-12, INV-16; AGENT-13, AGENT-16): NOEMA_PACK_SET_MANIFESTS maps each ref to the manifest of its pack, as a path inside that
// pack's own read-only mount `<NOEMA_PACK_SET_ROOT>/<ref>`. It only LOCATES a manifest: the SHA-256 of the manifest it finds must equal the tenant's binding, and a path outside the mount is
// refused. No error carries the root, a path or a value. Every pack here is SYNTHETIC test data.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func mapEnv(root, manifests string) Env {
	e := envMap{EnvPackSetRoot: root, EnvPackSetManifests: manifests, EnvPackMaxBytes: "1048576"}
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

// Each ref is loaded through the manifest the setting maps it to, and the single pack's manifest setting is not read.
func TestEachRefIsLoadedThroughTheManifestTheSettingMapsItTo(t *testing.T) {
	root := ldRoot(t, "fin@1", "acct@1")
	l, err := newDirPackLoader(mapEnv(root, "fin@1="+psrcManifest+" acct@1="+psrcManifest))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"fin@1", "acct@1"} {
		v, err := l.Load(ref)
		if err != nil || v.ManifestSHA256 != ldManifestHashOf(t, ldVertical(t, ref)) || v.Ref != ref { // each ref is its own vertical's pack (A1201)
			t.Errorf("%s: %+v, %v; want the verified pack with the hash of its manifest", ref, v.Ref, err)
		}
	}
}

// A ref the setting does not map is refused: there is no default manifest once the setting is given.
func TestARefTheSettingDoesNotMapIsRefusedAndNoDefaultManifestStandsInForIt(t *testing.T) {
	l, err := newDirPackLoader(mapEnv(ldRoot(t, "fin@1", "acct@1"), "fin@1="+psrcManifest))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := l.Load("acct@1"); err == nil || v.Members != nil {
		t.Fatalf("an unmapped ref: members %v, err %v; want no pack and an error", v.Members, err)
	}
}

// A1187(2): the setting only locates a manifest. A manifest it finds whose hash is not the tenant's binding gives no set (ErrUnverified), whatever the file verifies against.
func TestAMappedManifestWhoseHashIsNotTheBindingGivesNoSet(t *testing.T) {
	root := ldRoot(t, "fin@1")
	other := psrcManifest + ".alt"
	raw, err := os.ReadFile(filepath.Join(root, "fin@1", psrcManifest))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fin@1", other), append(raw, '\n'), 0o644); err != nil { // the same files and sums, one byte more: a valid manifest with another hash
		t.Fatal(err)
	}
	l, err := newDirPackLoader(mapEnv(root, "fin@1="+other))
	if err != nil {
		t.Fatal(err)
	}
	b := &fakePackBindings{byTenant: map[string][]packset.Binding{"ten_aa": {{Ref: "fin@1", ManifestSHA256: ldManifestHash(t)}}}}
	rec := &fakePackRecorder{}
	if _, err := composePackSet(context.Background(), "ten_aa", b, l, rec); !errors.Is(err, packset.ErrUnverified) {
		t.Fatalf("a manifest that is not the bound one: %v; want ErrUnverified", err)
	}
	if len(rec.got) != 0 {
		t.Errorf("PACK_LOADED was recorded for a set that was not built: %v", rec.got)
	}
	l, err = newDirPackLoader(mapEnv(root, "fin@1="+psrcManifest))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := composePackSet(context.Background(), "ten_aa", b, l, rec); err != nil {
		t.Errorf("the bound manifest: %v; want the set", err)
	}
}

// A1187(2): a path that leaves the pack's own mount is refused, whether it climbs out, is absolute, or goes through a link that points out; no error names the root or the path.
func TestAManifestPathOutsideThePacksMountIsRefusedAndNamesNoPath(t *testing.T) {
	root := ldRoot(t, "fin@1", "acct@1")
	for _, bad := range []string{"../acct@1/" + psrcManifest, "/etc/passwd", "fintech/../../acct@1/" + psrcManifest, "./" + psrcManifest, "", "fintech//manifest.v1.json"} {
		_, err := newDirPackLoader(mapEnv(root, "fin@1="+bad))
		if err == nil || strings.Contains(err.Error(), root) || (bad != "" && strings.Contains(err.Error(), bad)) {
			t.Errorf("path %q: %v; want a refusal that names neither the root nor the path", bad, err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "acct@1", "fintech"), filepath.Join(root, "fin@1", "linked")); err != nil {
		t.Fatal(err)
	}
	l, err := newDirPackLoader(mapEnv(root, "fin@1=linked/manifest.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := l.Load("fin@1"); err == nil || v.Members != nil || strings.Contains(err.Error(), root) {
		t.Errorf("a link that points out of the mount: members %v, err %v; want a refusal that names no path", v.Members, err)
	}
}

// A malformed setting stops the composition and names the setting, never a value: no `=`, a ref that is not plain, a ref twice.
func TestAMalformedManifestsSettingNamesTheSettingAndNoValue(t *testing.T) {
	root := ldRoot(t, "fin@1")
	for _, bad := range []string{"fin@1", "FIN@1=" + psrcManifest, "../x@1=" + psrcManifest, "fin@1=" + psrcManifest + " fin@1=" + psrcManifest, "=" + psrcManifest} {
		_, err := newDirPackLoader(mapEnv(root, bad))
		if err == nil || !strings.Contains(err.Error(), EnvPackSetManifests) || strings.Contains(err.Error(), "FIN@1") || strings.Contains(err.Error(), "../x") {
			t.Errorf("%q: %v; want an error that names %s and no value", bad, err, EnvPackSetManifests)
		}
	}
}
