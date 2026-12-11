package packload_test

// A1190, A1201 (manifest.v2; REQ-TRU-016, REQ-OPS-003; INV-14, INV-16; AGENT-15, AGENT-16): the manifest's id is `<name>.manifest` for any pack, and a caller that knows which pack it
// is loading (the tenant's binding names it) loads through LoadAs, which refuses a manifest whose id is not that one. No id is fixed here: the expected id is always the caller's. The packs
// are SYNTHETIC and made per test.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// withID rewrites the sealed manifest with another id and nothing else changed.
func withID(t *testing.T, w *world, id string) {
	t.Helper()
	p := filepath.Join(w.dir, filepath.FromSlash(manifestRel))
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"demo.manifest"`) {
		t.Fatal("the sealed manifest does not carry the id this test replaces")
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), `"demo.manifest"`, `"`+id+`"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A1190: the id is a lower-case name and `.manifest`; any other shape makes the manifest unusable, whatever the caller expects.
func TestAManifestIdThatIsNotANameDotManifestIsRefused(t *testing.T) {
	for _, id := range []string{"demo", "Demo.manifest", "demo.manifest.x", "demo.pack", "demo.Manifest", ".manifest", "1demo.manifest", "de-mo.manifest", "demo.x.manifest", "demo manifest", "demo.manifest\n"} {
		w := newWorld(t)
		withID(t, w, id)
		p, err := w.load()
		wantErr(t, "Load, id "+id, err, packload.ErrManifest, p)
		p, err = packload.LoadAs(w.dir, manifestRel, id, bound)
		if !errors.Is(err, packload.ErrManifest) && !errors.Is(err, packload.ErrConfig) {
			t.Errorf("LoadAs, id %q: got %v; want the manifest or the expectation refused", id, err)
		}
		if len(p.Pack) != 0 || p.ManifestID != "" {
			t.Errorf("LoadAs, id %q: a refused pack returned content", id)
		}
	}
}

// A1190: every name of the shape loads, and the pack carries the id the manifest names.
func TestAnyNameDotManifestLoadsAndThePackCarriesIt(t *testing.T) {
	for _, id := range []string{"demo.manifest", "a.manifest", "gw_syn2.manifest"} {
		w := newWorld(t)
		withID(t, w, id)
		p, err := w.load()
		if err != nil {
			t.Fatalf("id %q: %v", id, err)
		}
		if p.ManifestID != id {
			t.Errorf("id %q: the pack carries %q", id, p.ManifestID)
		}
	}
}

// A1201: a caller that expects the id the manifest names gets the verified pack, with that id.
func TestLoadAsTheIdTheManifestNamesLoadsTheVerifiedPack(t *testing.T) {
	w := newWorld(t)
	p, err := packload.LoadAs(w.dir, manifestRel, "demo.manifest", bound)
	if err != nil {
		t.Fatal(err)
	}
	if p.ManifestID != "demo.manifest" || string(p.Pack) != packBody || !strings.HasPrefix(p.ManifestSHA256, "sha256:") {
		t.Errorf("id %q, pack %q, hash %q", p.ManifestID, p.Pack, p.ManifestSHA256)
	}
}

// A1201: a manifest that verifies but names another pack than the one the caller expects is refused with ErrManifestID, and the refusal names neither id, the directory nor a path.
func TestLoadAsAnotherIdThanTheManifestsIsRefused(t *testing.T) {
	w := newWorld(t)
	p, err := packload.LoadAs(w.dir, manifestRel, "elsewhere.manifest", bound)
	wantErr(t, "another id", err, packload.ErrManifestID, p)
	if p.ManifestID != "" || p.ManifestSHA256 != "" {
		t.Errorf("a refused pack carries id %q, hash %q", p.ManifestID, p.ManifestSHA256)
	}
	if err != nil {
		for _, s := range []string{"elsewhere", "demo", w.dir, manifestRel} {
			if strings.Contains(err.Error(), s) {
				t.Errorf("the refusal names %q: %v", s, err)
			}
		}
	}
}

// A1201: the expected id must itself be of the shape; an empty or malformed expectation is the caller's configuration, refused before anything is read.
func TestLoadAsWithNoUsableExpectedIdIsAConfigurationRefusal(t *testing.T) {
	w := newWorld(t)
	for _, id := range []string{"", "demo", "Demo.manifest", "demo.manifest.x"} {
		p, err := packload.LoadAs(w.dir, manifestRel, id, bound)
		wantErr(t, "expected id "+id, err, packload.ErrConfig, p)
	}
}

// A1201 (Codex P1 on noema#1507): a manifest that names the expected id but pins a pack file of another pack is refused too. The pack file's own `pack_id` is the name the expected id carries;
// otherwise a resealed manifest would serve one pack's data under another pack's ref.
func TestLoadAsAPackFileOfAnotherPackUnderTheExpectedManifestIdIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"another pack_id":            `{"pack_id":"elsewhere","pack_version":"1.0.0"}`,
		"no pack_id":                 `{"pack_version":"1.0.0"}`,
		"a pack_id that is not text": `{"pack_id":7}`,
	} {
		w := newWorld(t)
		w.write(packRel, body)
		w.resealed()
		if _, err := w.load(); err != nil {
			t.Fatalf("%s: the resealed pack must still verify for this test to mean anything: %v", name, err)
		}
		p, err := packload.LoadAs(w.dir, manifestRel, "demo.manifest", bound)
		wantErr(t, name, err, packload.ErrManifestID, p)
		if err != nil && strings.Contains(err.Error(), "elsewhere") {
			t.Errorf("%s: the refusal names the pack: %v", name, err)
		}
	}
}
