package modesource_test

// EXE-18 (A2116; REQ-TRU-017, REQ-TRU-016, REQ-SEC-004; INV-12, INV-16): whose evidence counts for GOVERNED when a tenant is bound to several packs, through the real store and a real PostgreSQL. SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// setPack is a pack that declares capGov, or nothing the tests ask for.
type setPack struct {
	fakePack
	ref, hash string
	declares  bool
	prohibits bool
}

func (p setPack) Registered(id string) bool   { return p.declares && id == capGov }
func (p setPack) IsProhibited(id string) bool { return p.prohibits && id == capGov }
func (p setPack) Governed(id string) (string, string, bool) {
	if p.Registered(id) {
		return connector, command, true
	}
	return "", "", false
}
func (p setPack) Ref() string            { return p.ref }
func (p setPack) ManifestSHA256() string { return p.hash }

var (
	console   = fakePack{handoff: toTheConsole()}
	declaring = setPack{fakePack: console, ref: packRef, hash: hashOf("a"), declares: true} // validRecord is its evidence
	other     = setPack{ref: "oth@1.0.0", hash: hashOf("b")}
	second    = setPack{fakePack: console, ref: "sec@1.0.0", hash: hashOf("c"), declares: true}
	forbids   = setPack{fakePack: console, ref: "pro@1.0.0", hash: hashOf("e"), prohibits: true}
)

// bind binds a pack to a tenant the only way the database allows: the migrating role's function.
func (w *world) bind(tenant, ref, hash string) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), `SELECT bind_tenant_pack($1, $2, $3, 'en-NG')`, tenant, ref, hash); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) storeOf(files fstest.MapFS, packs ...modesource.Pack) (*modesource.Sources, *modestore.Store) {
	w.t.Helper()
	ev, err := modesource.LoadEvidence(files)
	if err != nil {
		w.t.Fatal(err)
	}
	src, err := modesource.New(modesource.Config{Logins: w.admins, Packs: packs, Evidence: ev, PolicyCap: modes.Governed, Clock: w.clk, Timeout: 5 * time.Second,
		Custody: heldCustody{}}) // the pack set is under test here, not the key custody (custody_test.go): a real tenant's GOVERNED needs a held custody too (SEC-24, A2017)
	if err != nil {
		w.t.Fatal(err)
	}
	return src, &modestore.Store{RealStanding: true, AssistedOpen: true, Logins: w.admins, Appender: w.appnd, Sources: src, Clock: w.clk, Timeout: 5 * time.Second}
}

func setOp(tenant string) modes.Operator {
	return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp, TokenID: nextToken()}
}

var tokens atomic.Int64

// nextToken is a verified token's once-only id: a new one for each operator action.
func nextToken() string { return fmt.Sprintf("jti_op_%d", tokens.Add(1)) }

// The evidence that counts is that of the one pack of the tenant's set that declares the capability (A2116). Tenant A is bound to `bound`; both are real tenants unless said.
func TestTheEvidenceOfTheOneDeclaringPackCounts(t *testing.T) {
	ours := map[string]string{"tst.cap.example_write.json": validRecord}
	theirs := map[string]string{"tst.cap.example_write.json": strings.Replace(validRecord, packRef, other.ref, 1)}
	newer := map[string]string{"tst.cap.example_write.json": strings.Replace(validRecord, packRef, "tst@1.0.1", 1)}
	for name, c := range map[string]struct {
		bound  []setPack
		loaded []modesource.Pack
		files  map[string]string
		class  string
		says   string // in the refusal; empty when GOVERNED is granted
	}{
		"one of two declares it, with its evidence":       {[]setPack{declaring, other}, []modesource.Pack{declaring, other}, ours, "REAL", ""},
		"whichever is the process's own":                  {[]setPack{declaring, other}, []modesource.Pack{other, declaring}, ours, "REAL", ""},
		"a pack that is loaded and not bound counts not":  {[]setPack{declaring, other}, []modesource.Pack{declaring, other, second}, ours, "REAL", ""},
		"one declares it, a synthetic tenant, no record":  {[]setPack{declaring, other}, []modesource.Pack{declaring, other}, nil, "SYNTHETIC", ""},
		"one declares it, no record":                      {[]setPack{declaring, other}, []modesource.Pack{declaring, other}, nil, "REAL", "evidence"},
		"one declares it, another pack's evidence record": {[]setPack{declaring, other}, []modesource.Pack{declaring, other}, theirs, "REAL", "pack"},
		"one declares it, another version's evidence":     {[]setPack{declaring, other}, []modesource.Pack{declaring, other}, newer, "REAL", "pack"},
		"none declares it":                                {[]setPack{other}, []modesource.Pack{declaring, other}, ours, "SYNTHETIC", "none does"},
		"two declare it":                                  {[]setPack{declaring, second}, []modesource.Pack{declaring, second}, ours, "SYNTHETIC", "two packs"},
		"one declares it and another prohibits it":        {[]setPack{declaring, forbids}, []modesource.Pack{declaring, forbids}, ours, "SYNTHETIC", "two packs"},
		"a bound pack is not loaded":                      {[]setPack{declaring, other}, []modesource.Pack{declaring}, ours, "SYNTHETIC", "cannot be read"},
		"a bound pack has another manifest": {[]setPack{declaring, {ref: other.ref, hash: hashOf("d")}}, []modesource.Pack{declaring, other}, ours, "SYNTHETIC",
			"cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.classify(tenantA, c.class)
			w.qualify(tenantA, "A", time.Hour)
			for i, p := range c.bound {
				w.bind(tenantA, []string{"va@1", "vb@1"}[i], p.hash)
			}
			w.choose(t, tenantA, "", 0)
			w.bind(tenantB, "vc@1", second.hash) // another tenant's pack is never this one's
			files := fstest.MapFS{}
			for f, body := range c.files {
				files[f] = &fstest.MapFile{Data: []byte(body)}
			}
			_, st := w.storeOf(files, c.loaded...)
			set := func(version int64, m modes.WriteMode) (modestore.Result, error) {
				return st.Set(ctx(t), corr, setOp(tenantA), modes.Request{CapabilityID: capGov, ExpectedVersion: version, ReadEnabled: true, WriteMode: m})
			}
			if _, err := set(0, modes.WriteShadow); err != nil {
				t.Fatalf("SHADOW: %v", err)
			}
			res, err := set(1, modes.WriteGoverned)
			if c.says == "" {
				if err != nil || res.Effective != modes.Governed {
					t.Fatalf("GOVERNED: %+v %v", res, err)
				}
				return
			}
			if modes.CodeOf(err) != modes.CodeGovernedEvidence || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("GOVERNED: %+v %v; want a refusal that says %q", res, err, c.says)
			}
			var mode string
			var n int
			if err := w.admin.QueryRow(ctx(t), `SELECT count(*), min(write_mode) FROM capability_mode_config WHERE tenant_id = $1`, tenantA).Scan(&n, &mode); err != nil || n != 1 || mode != "SHADOW" {
				t.Fatalf("the prior mode was not kept: %d rows, %s, %v", n, mode, err)
			}
		})
	}
}

// The handoff that counts is that of the declaring pack too (A2046, A2116): one that another pack of the set declares, for its own capabilities, is not where this one's matters go.
func TestTheHandoffIsThatOfTheDeclaringPack(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantA, "SYNTHETIC")
	w.choose(t, tenantA, "", 0)
	w.bind(tenantA, "va@1", declaring.hash)
	w.bind(tenantA, "vb@1", other.hash)
	silent, speaks := declaring, other
	silent.fakePack, speaks.fakePack = fakePack{}, console
	src, st := w.storeOf(nil, speaks, silent)
	_, err := st.Set(ctx(t), corr, setOp(tenantA), modes.Request{CapabilityID: capGov, ReadEnabled: true, WriteMode: modes.WriteGoverned})
	if modes.CodeOf(err) != modes.CodeHandoffUndeclared {
		t.Errorf("GOVERNED: %v", err)
	}
	if c, err := src.Caps(ctx(t), tenantA, capGov); err != nil || c.Pack != modes.Assisted {
		t.Errorf("a stored GOVERNED: %+v %v; want it held at ASSISTED", c, err)
	}
}

// A capability no pack of the tenant's set declares, or two do, has no pack to cap it: nothing is in force for it.
func TestTheCapsAreThoseOfTheDeclaringPack(t *testing.T) {
	w := newWorld(t)
	w.qualify(tenantA, "A", time.Hour)
	w.bind(tenantA, "va@1", declaring.hash)
	w.bind(tenantA, "vb@1", other.hash)
	w.bind(tenantB, "va@1", other.hash)
	w.choose(t, tenantA, "", 0)
	src, _ := w.storeOf(nil, other, declaring)
	if c, err := src.Caps(ctx(t), tenantA, capGov); err != nil || c.Pack != modes.Governed || c.Tier != modes.Governed {
		t.Errorf("the declaring pack: %+v %v", c, err)
	}
	if c, err := src.Caps(ctx(t), tenantB, capGov); err != nil || c.Pack != modes.Off {
		t.Errorf("a set that does not declare it: %+v %v", c, err)
	}
	w.bind(tenantA, "vc@1", second.hash)
	src, _ = w.storeOf(nil, declaring, other, second) // the process's own pack is one of the two, and does not win by it
	if c, err := src.Caps(ctx(t), tenantA, capGov); err != nil || c.Pack != modes.Off {
		t.Errorf("two declare it: %+v %v", c, err)
	}
	// with no destination either: the pack set is what holds it, and no one pack's hold is named
	w.bind(tenantB, "vb@1", declaring.hash)
	w.bind(tenantB, "vc@1", second.hash)
	if c, err := src.Caps(ctx(t), tenantB, capGov); err != nil || c.Pack != modes.Off || c.Hold != "" || c.PackVersion != "" {
		t.Errorf("not exactly one declares it, and no destination: %+v %v", c, err)
	}
}

// The committed packs load as the core loads them, each verified through its own manifest; the process's own pack is not listed twice.
func TestThePacksOfTheSetAreLoadedThroughTheirManifests(t *testing.T) {
	root := t.TempDir()
	packs, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "packs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"fin@1", "acct@1", "tel@1"} {
		if err := os.Symlink(packs, filepath.Join(root, ref)); err != nil {
			t.Fatal(err)
		}
	}
	good := modesource.PackSettings{Dir: packs, Manifest: "fintech/manifest.v3.json", MaxBytes: 1 << 22, SetRoot: root, SetManifests: "fin@1=fintech/manifest.v3.json acct@1=acct/manifest.v3.json"}
	got, err := modesource.LoadPacks(good)
	if err != nil || len(got) != 2 {
		t.Fatalf("%d packs, %v; want the two", len(got), err)
	}
	want := map[string]bool{}
	for _, m := range []string{"fintech", "acct"} {
		raw, err := os.ReadFile(filepath.Join(packs, m, "manifest.v3.json"))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		want["sha256:"+hex.EncodeToString(sum[:])] = true
	}
	for _, p := range got {
		delete(want, p.ManifestSHA256())
	}
	if len(want) != 0 {
		t.Errorf("not among the packs: %v", slices.Collect(maps.Keys(want)))
	}
	one := good
	one.SetRoot, one.SetManifests = "", ""
	if got, err := modesource.LoadPacks(one); err != nil || len(got) != 1 {
		t.Errorf("no set: %d, %v", len(got), err)
	}
	for name, spoil := range map[string]func(*modesource.PackSettings){
		"no root":                     func(s *modesource.PackSettings) { s.SetRoot = "" },
		"no manifests":                func(s *modesource.PackSettings) { s.SetManifests = "" },
		"manifests that are not":      func(s *modesource.PackSettings) { s.SetManifests = "fin@1" },
		"a manifest outside":          func(s *modesource.PackSettings) { s.SetManifests = "fin@1=../fintech/manifest.v3.json" },
		"a ref of another pack":       func(s *modesource.PackSettings) { s.SetManifests = "tel@1=fintech/manifest.v3.json" },
		"a pack that is not there":    func(s *modesource.PackSettings) { s.SetManifests = "fin@2=fintech/manifest.v3.json" },
		"the process's own pack gone": func(s *modesource.PackSettings) { s.Manifest = "fintech/none.json" },
	} {
		s := good
		spoil(&s)
		if got, err := modesource.LoadPacks(s); err == nil {
			t.Errorf("%s: %d packs loaded", name, len(got))
		} else if strings.Contains(err.Error(), root) || strings.Contains(err.Error(), packs) {
			t.Errorf("%s: the error names a path: %v", name, err)
		}
	}
}
