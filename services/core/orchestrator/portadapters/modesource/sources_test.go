package modesource_test

// TRU-22 (REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34; SoT v1.18 §39): what the store's three sources answer, and the end-to-end rule "GOVERNED on a real tenant needs the committed capability evidence record
// (no waiver route, A1895)". SYNTHETIC.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

const validRecord = `{"schema_version":"1.0","label":"VALIDATED","capability_id":"tst.cap.example_write","pack_version":"tst@1.0.0","connector_id":"synthetic-conn","connector_qualification_tier":"A",
"evidence_to_enter_governed":{"independent_case_count":1,"selection_method":"SYNTHETIC method","bound_method":"SYNTHETIC bound","blocking_failure_classes":["SYNTHETIC class"]},
"evidence_to_raise_autonomy_or_exposure":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"founder_waiver":null,"record_committed_in":"0123456789abcdef"}`

func (w *world) sources(t *testing.T, files fstest.MapFS, policy modes.Mode) *modesource.Sources {
	t.Helper()
	ev, err := modesource.LoadEvidence(files)
	if err != nil {
		t.Fatal(err)
	}
	s, err := modesource.New(modesource.Config{Logins: w.admins, Pack: fakePack{}, Evidence: ev, PolicyCap: policy, Clock: w.clk, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var _ modestore.Sources = (*modesource.Sources)(nil)

func TestATenantIsRealUnlessItWasProvisionedAsSynthetic(t *testing.T) { // REQ-TRU-017; design note section 9, item 4: the safer reading
	w := newWorld(t)
	s := w.sources(t, nil, modes.Governed)
	w.classify(tenantA, "SYNTHETIC")
	for tenant, want := range map[string]bool{tenantA: true, tenantB: false} {
		got, err := s.SyntheticTenant(ctx(t), tenant)
		if err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", tenant, got, err, want)
		}
	}
	w.classify(tenantB, "REAL")
	if got, err := s.SyntheticTenant(ctx(t), tenantB); err != nil || got {
		t.Errorf("a tenant provisioned as REAL: %v %v", got, err)
	}
}

func TestATenantWithNoAdminLoginIsAFaultNotAClass(t *testing.T) { // fail closed
	w := newWorld(t)
	s := w.sources(t, nil, modes.Governed)
	if _, err := s.SyntheticTenant(ctx(t), "ten_zz"); err == nil {
		t.Fatal("a tenant with no login was given a class")
	}
}

func TestTheClassIsProvisioningDataNoRuntimeLoginCanSetOrChange(t *testing.T) { // REQ-TRU-017: an operator must not make their own tenant synthetic
	w := newWorld(t)
	w.classify(tenantA, "REAL")
	for _, stmt := range []string{
		`SELECT tenant_class_set('ten_bb', 'SYNTHETIC')`,
		`INSERT INTO tenant_class (tenant_id, class, set_by) VALUES ('ten_bb', 'SYNTHETIC', 'x')`,
		`UPDATE tenant_class SET class = 'SYNTHETIC'`, `DELETE FROM tenant_class`,
	} {
		if _, err := w.admins[tenantA].Exec(ctx(t), stmt); err == nil {
			t.Errorf("the tenant's admin login ran: %s", stmt)
		}
	}
	for _, stmt := range []string{`UPDATE tenant_class SET class = 'SYNTHETIC'`, `DELETE FROM tenant_class`, `TRUNCATE tenant_class`, `SELECT tenant_class_set('ten_aa', 'SYNTHETIC')`, `SELECT tenant_class_set('ten_bb', 'OTHER')`} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("the owner ran: %s", stmt)
		}
	}
	s := w.sources(t, nil, modes.Governed)
	if got, err := s.SyntheticTenant(ctx(t), tenantA); err != nil || got {
		t.Errorf("tenant A: %v %v", got, err)
	}
}

func TestTheCapsAreThePacksTheQualificationsAndThePolicys(t *testing.T) { // REQ-TRU-017, REQ-EXE-010, INV-34
	w := newWorld(t)
	s := w.sources(t, nil, modes.Assisted)
	caps := func(tenant, id string) modes.Caps {
		t.Helper()
		c, err := s.Caps(ctx(t), tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if c := caps(tenantA, capPlain); c != (modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Assisted}) {
		t.Errorf("a plain capability: %+v", c)
	}
	if c := caps(tenantA, capBanned); c.Pack != modes.Off {
		t.Errorf("a prohibited capability: %+v", c)
	}
	if c := caps(tenantA, capNone); c.Pack != modes.Off {
		t.Errorf("an unknown capability: %+v", c)
	}
	if c := caps(tenantA, capGov); c.Tier != modes.Shadow {
		t.Errorf("a governed write with no qualification: %+v", c)
	}
	w.qualify(tenantA, "A", time.Hour)
	if c := caps(tenantA, capGov); c.Tier != modes.Governed {
		t.Errorf("tier A: %+v", c)
	}
	if c := caps(tenantB, capGov); c.Tier != modes.Shadow {
		t.Errorf("the other tenant has no qualification: %+v", c)
	}
	w.clk.Advance(2 * time.Hour)
	if c := caps(tenantA, capGov); c.Tier != modes.Shadow {
		t.Errorf("an expired qualification: %+v", c)
	}
}

func TestATierBCapsAtAssisted(t *testing.T) { // REQ-EXE-010
	w := newWorld(t)
	w.qualify(tenantA, "B", time.Hour)
	c, err := w.sources(t, nil, modes.Governed).Caps(ctx(t), tenantA, capGov)
	if err != nil || c.Tier != modes.Assisted {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestGovernedOnARealTenantNeedsACommittedEvidenceRecord(t *testing.T) { // SoT §39 "No silent downgrade"; D-25; REQ-TRU-017: the source, end to end through the real store
	w := newWorld(t)
	w.qualify(tenantA, "A", 24*time.Hour)
	store := func(s *modesource.Sources) *modestore.Store {
		return &modestore.Store{RealStanding: true, Logins: w.admins, Appender: w.appnd, Sources: s, Clock: w.clk, Timeout: 5 * time.Second}
	}
	op := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenantA, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	raise := modes.Request{CapabilityID: capGov, ExpectedVersion: 0, ReadEnabled: true, WriteMode: modes.WriteGoverned}

	// the repository's default: no record at all
	if _, err := store(w.sources(t, nil, modes.Governed)).Set(ctx(t), corr, op, raise); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Fatalf("no record: %v", err)
	}
	// a SYNTHETIC record satisfies nothing on a real tenant
	synthetic := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(replace(validRecord, `"VALIDATED"`, `"SYNTHETIC"`))}}
	if _, err := store(w.sources(t, synthetic, modes.Governed)).Set(ctx(t), corr, op, raise); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Fatalf("a SYNTHETIC record: %v", err)
	}
	// a record gathered under another pack version, another connector or another tier does not count
	for name, rec := range map[string]string{
		"pack":      replace(validRecord, `tst@1.0.0`, `tst@2.0.0`),
		"connector": replace(validRecord, `synthetic-conn`, `other-conn`),
		"tier":      replace(validRecord, `"connector_qualification_tier":"A"`, `"connector_qualification_tier":"B"`),
		"template":  `{"schema_version":"1.0","label":"VALIDATED","capability_id":"tst.cap.example_write","pack_version":null,"connector_id":null,"connector_qualification_tier":null,"evidence_to_enter_governed":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"evidence_to_raise_autonomy_or_exposure":{"independent_case_count":null,"selection_method":null,"bound_method":null,"blocking_failure_classes":[]},"founder_waiver":null,"record_committed_in":"0123456789abcdef"}`,
	} {
		files := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(rec)}}
		if _, err := store(w.sources(t, files, modes.Governed)).Set(ctx(t), corr, op, raise); modes.CodeOf(err) != modes.CodeGovernedEvidence {
			t.Errorf("%s: %v", name, err)
		}
	}
	if rows := w.versions(t, tenantA); rows != 0 {
		t.Fatalf("%d versions were written by refusals", rows)
	}
	// the matching committed record is accepted
	good := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}
	res, err := store(w.sources(t, good, modes.Governed)).Set(ctx(t), corr, op, raise)
	if err != nil || res.Config.Version != 1 || res.Effective != modes.Governed {
		t.Fatalf("the matching record: %+v %v", res, err)
	}
}

func TestASyntheticTenantMayBeGovernedWithoutARecordAndARealOneMayBeAssisted(t *testing.T) { // SoT §39: the evidence is for a real tenant only
	w := newWorld(t)
	w.classify(tenantA, "SYNTHETIC")
	st := &modestore.Store{RealStanding: true, Logins: w.admins, Appender: w.appnd, Sources: w.sources(t, nil, modes.Governed), Clock: w.clk, Timeout: 5 * time.Second}
	op := func(tenant string) modes.Operator {
		return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	}
	if _, err := st.Set(ctx(t), corr, op(tenantA), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteGoverned}); err != nil {
		t.Errorf("a synthetic tenant: %v", err)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantB), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteGoverned}); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Errorf("a real tenant: %v", err)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantB), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteAssisted}); err != nil {
		t.Errorf("ASSISTED on a real tenant needs no record: %v", err)
	}
}

func TestASourceThatCannotAnswerIsAFaultAndTheConfigurationIsRequired(t *testing.T) { // AGENT-16
	w := newWorld(t)
	good := modesource.Config{Logins: w.admins, Pack: fakePack{}, Evidence: modesource.Evidence{}, PolicyCap: modes.Governed, Clock: w.clk, Timeout: time.Second}
	for name, f := range map[string]func(*modesource.Config){
		"no logins": func(c *modesource.Config) { c.Logins = nil }, "no pack": func(c *modesource.Config) { c.Pack = nil },
		"no clock": func(c *modesource.Config) { c.Clock = nil }, "no timeout": func(c *modesource.Config) { c.Timeout = 0 },
		"an unknown policy cap": func(c *modesource.Config) { c.PolicyCap = modes.Mode(9) },
	} {
		c := good
		f(&c)
		if _, err := modesource.New(c); err == nil {
			t.Errorf("%s: built", name)
		}
	}
	s, err := modesource.New(good)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Caps(ctx(t), "ten_zz", capGov); err == nil {
		t.Error("a governed write for a tenant with no login was given caps")
	}
	if _, err := s.Governed(ctx(t), "ten_zz", capGov); err == nil {
		t.Error("a tenant with no login was given a basis")
	}
}

func TestTheBasisCarriesThePackTheConnectorAndTheTier(t *testing.T) { // REQ-TRU-017: the operator supplies none of it
	w := newWorld(t)
	w.qualify(tenantA, "A", time.Hour)
	files := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}
	b, err := w.sources(t, files, modes.Governed).Governed(ctx(t), tenantA, capGov)
	if err != nil || b.PackVersion != packRef || b.ConnectorID != connector || b.Tier != "A" || b.Evidence == nil || string(b.Evidence.CapabilityId) != capGov {
		t.Fatalf("%+v %v", b, err)
	}
	b, err = w.sources(t, nil, modes.Governed).Governed(ctx(t), tenantA, capPlain)
	if err != nil || b.Evidence != nil || b.ConnectorID != "" || b.Tier != "" || b.PackVersion != packRef {
		t.Fatalf("a plain capability with no record: %+v %v", b, err)
	}
	w.clk.Advance(2 * time.Hour)
	if b, err := w.sources(t, files, modes.Governed).Governed(ctx(t), tenantA, capGov); err != nil || b.Tier != "" {
		t.Fatalf("an expired qualification is no tier: %+v %v", b, err)
	}
}

func (w *world) versions(t *testing.T, tenant string) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM capability_mode_config WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func replace(s, old, new string) string {
	out := ""
	for i := 0; i < len(s); {
		if len(s)-i >= len(old) && s[i:i+len(old)] == old {
			out += new
			i += len(old)
			continue
		}
		out += string(s[i])
		i++
	}
	return out
}

// REQ-TRU-017, REQ-EXE-010: the Pack the production sources read is the loaded Trust pack's own registry and descriptor bindings, never a list written beside it.
func TestThePackFactsAreTheLoadedPacks(t *testing.T) {
	p, err := trustpack.LoadPack(os.DirFS(filepath.Join("..", "..", "..", "..", "..", "packs")), "fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := modesource.FromTrustPack(p)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := p.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if pack.Ref() != p.Ref() || pack.Ref() == "" {
		t.Errorf("ref %q", pack.Ref())
	}
	descs, _ := p.DescriptorsV3()
	governed := 0
	for _, d := range descs {
		id := string(d.CapabilityId)
		if pack.Registered(id) != reg.Registered(id) || pack.IsProhibited(id) != reg.IsProhibited(id) {
			t.Errorf("%s: the registry facts differ", id)
		}
		c, cmd, ok := pack.Governed(id)
		if want := d.GovernedWrite != nil && d.AdapterBinding != nil; ok != want {
			t.Errorf("%s: governed %v, want %v", id, ok, want)
		} else if ok {
			governed++
			if c != d.AdapterBinding.ConnectorRef || cmd != d.AdapterBinding.Command {
				t.Errorf("%s: binding %s %s", id, c, cmd)
			}
		}
	}
	if pack.Registered("tst.cap.not_in_the_pack") || pack.IsProhibited("tst.cap.not_in_the_pack") {
		t.Error("a capability the pack does not hold is registered")
	}
	if _, err := modesource.FromTrustPack(&trustpack.Pack{}); err == nil {
		t.Error("a zero pack was accepted")
	}
	t.Logf("%d governed writes read from the pack", governed)
}

// A1792 (d), REQ-TRU-017: a real tenant has NO waiver path to GOVERNED. A record that carries a waiver, even a well-formed one for a committed decision, is refused through the real store; the same record
// is accepted on a SYNTHETIC tenant (which needs no evidence), and the real evidence record (null waiver) still passes on a real tenant.
func TestARealTenantHasNoWaiverPathToGoverned(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantB, "SYNTHETIC")
	rec := replace(replace(validRecord, `"founder_waiver":null`, `"founder_waiver":"DEC-2026-12-22-synthetic-waiver"`), `tst@1.0.0`, `tst@9.9.9`)
	files := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(rec)}}
	st := &modestore.Store{RealStanding: true, Logins: w.admins, Appender: w.appnd, Sources: w.sources(t, files, modes.Governed), Clock: w.clk, Timeout: 5 * time.Second}
	op := func(tenant string) modes.Operator {
		return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	}
	w.qualify(tenantA, "A", 24*time.Hour)
	raise := modes.Request{CapabilityID: capGov, ReadEnabled: true, WriteMode: modes.WriteGoverned}
	if _, err := st.Set(ctx(t), corr, op(tenantA), raise); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Fatalf("a waiver on a real tenant: %v", err)
	}
	if rows := w.versions(t, tenantA); rows != 0 {
		t.Fatalf("the refusal wrote %d versions", rows)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantB), raise); err != nil {
		t.Fatalf("a synthetic tenant needs no evidence: %v", err)
	}
	good := &modestore.Store{RealStanding: true, Logins: w.admins, Appender: w.appnd, Sources: w.sources(t, fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}, modes.Governed), Clock: w.clk, Timeout: 5 * time.Second}
	if _, err := good.Set(ctx(t), corr, op(tenantA), raise); err != nil {
		t.Fatalf("the committed evidence record on a real tenant: %v", err)
	}
	// the same record on another capability does not stand for it
	other := fstest.MapFS{"tst.cap.plain.json": {Data: []byte(replace(rec, "tst.cap.example_write", "tst.cap.other"))}}
	if _, err := modesource.LoadEvidence(other); err == nil {
		t.Error("a record for another capability was loaded under this one's name")
	}
}

// bindPack binds a pack to a tenant the only way the database allows: the migrating role's function.
func (w *world) bindPack(tenant, ref string) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), `SELECT bind_tenant_pack($1, $2, $3, 'en-NG')`, tenant, ref, "sha256:"+strings.Repeat("a", 64)); err != nil {
		w.t.Fatal(err)
	}
}

// A1792 (e), REQ-TRU-017, REQ-SEC-004: a tenant bound to several packs is refused GOVERNED (real or synthetic class), with its prior mode kept; a tenant of one pack, and another tenant, are unaffected;
// the count is the tenant's own and an operator cannot change it.
func TestATenantBoundToSeveralPacksIsRefusedGoverned(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantA, "SYNTHETIC")
	w.classify(tenantB, "SYNTHETIC")
	w.bindPack(tenantA, "va@1")
	w.bindPack(tenantA, "vb@1")
	w.bindPack(tenantB, "va@1")
	src := w.sources(t, nil, modes.Governed)
	b, err := src.Governed(ctx(t), tenantA, capPlain)
	if err != nil || b.PacksBound != 2 {
		t.Fatalf("the basis of the tenant with two packs: %+v %v", b, err)
	}
	if b, err := src.Governed(ctx(t), tenantB, capPlain); err != nil || b.PacksBound != 1 {
		t.Fatalf("the basis of the tenant with one pack: %+v %v", b, err)
	}
	st := &modestore.Store{RealStanding: true, Logins: w.admins, Appender: w.appnd, Sources: src, Clock: w.clk, Timeout: 5 * time.Second}
	op := func(tenant string) modes.Operator {
		return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	}
	if _, err := st.Set(ctx(t), corr, op(tenantA), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteAssisted}); err != nil {
		t.Fatalf("ASSISTED with two packs: %v", err)
	}
	_, err = st.Set(ctx(t), corr, op(tenantA), modes.Request{CapabilityID: capPlain, ExpectedVersion: 1, ReadEnabled: true, WriteMode: modes.WriteGoverned})
	if modes.CodeOf(err) != modes.CodeGovernedEvidence || !strings.Contains(err.Error(), "packs") {
		t.Fatalf("GOVERNED with two packs: %v", err)
	}
	if rows := w.versions(t, tenantA); rows != 1 {
		t.Fatalf("the prior mode was not kept: %d versions", rows)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantB), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteGoverned}); err != nil {
		t.Fatalf("GOVERNED with one pack: %v", err)
	}
	// no runtime login can read or write the registry by itself
	if _, err := w.admins[tenantA].Exec(ctx(t), `SELECT bind_tenant_pack('ten_aa', 'vc@1', $1, 'en-NG')`, "sha256:"+strings.Repeat("b", 64)); err == nil {
		t.Error("the admin login bound a pack")
	}
}

func TestThePackIsLoadedThroughItsManifestAndNothingIsActivatedByLoadingIt(t *testing.T) { // SoT §39 "loading a pack never activates execution"
	w := newWorld(t)
	dir := filepath.Join("..", "..", "..", "..", "..", "packs")
	pack, err := modesource.LoadPackFacts(dir, "fintech/manifest.v3.json", 1<<22)
	if err != nil || pack.Ref() == "" {
		t.Fatalf("%v", err)
	}
	if w.versions(t, tenantA)+w.versions(t, tenantB) != 0 {
		t.Fatal("loading the pack wrote a setting")
	}
	for name, f := range map[string]func() error{
		"no directory":       func() error { _, err := modesource.LoadPackFacts("", "fintech/manifest.v3.json", 1<<22); return err },
		"no bound":           func() error { _, err := modesource.LoadPackFacts(dir, "fintech/manifest.v3.json", 0); return err },
		"a missing file":     func() error { _, err := modesource.LoadPackFacts(dir, "fintech/missing.json", 1<<22); return err },
		"a tiny bound":       func() error { _, err := modesource.LoadPackFacts(dir, "fintech/manifest.v3.json", 8); return err },
		"a path that leaves": func() error { _, err := modesource.LoadPackFacts(dir, "../README.md", 1<<22); return err },
	} {
		if err := f(); err == nil {
			t.Errorf("%s: loaded", name)
		} else if strings.Contains(err.Error(), dir) {
			t.Errorf("%s: the error names the path: %v", name, err)
		}
	}
}

// A1787, REQ-TRU-017: through the real store, a tenant of the REAL class cannot be raised to ASSISTED or GOVERNED while no real standing source is composed (the store's zero value), and a SYNTHETIC
// tenant can. Nothing is written by the refusal.
func TestARealTenantIsNotRaisedToAssistedWithoutARealStandingSource(t *testing.T) {
	w := newWorld(t)
	w.classify(tenantB, "SYNTHETIC")
	st := &modestore.Store{Logins: w.admins, Appender: w.appnd, Sources: w.sources(t, nil, modes.Governed), Clock: w.clk, Timeout: 5 * time.Second} // RealStanding: false
	op := func(tenant string) modes.Operator {
		return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	}
	for _, m := range []modes.WriteMode{modes.WriteAssisted, modes.WriteGoverned} {
		if _, err := st.Set(ctx(t), corr, op(tenantA), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: m}); modes.CodeOf(err) != modes.CodeInvalid {
			t.Errorf("a real tenant, %s: %v", m, err)
		}
	}
	if rows := w.versions(t, tenantA); rows != 0 {
		t.Fatalf("%d versions written by refusals", rows)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantA), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteShadow}); err != nil {
		t.Errorf("SHADOW needs no approver: %v", err)
	}
	if _, err := st.Set(ctx(t), corr, op(tenantB), modes.Request{CapabilityID: capPlain, ReadEnabled: true, WriteMode: modes.WriteAssisted}); err != nil {
		t.Errorf("a synthetic tenant: %v", err)
	}
}

// UI-08 slice 2 (REQ-UI-003, REQ-EXE-010, INV-34): what the capabilities screen shows of a connector is what the decision reads: the signed qualification's tier and end, found or not, expired or not.
func TestTheQualificationOfAConnectorIsFoundExpiredOrMissingAsTheTierCapReadsIt(t *testing.T) {
	w := newWorld(t)
	s := w.sources(t, nil, modes.Governed)
	q := func(tenant, capability string) modestore.Qualification {
		t.Helper()
		got, err := s.Qualification(ctx(t), tenant, capability)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := q(tenantA, capPlain); got.ConnectorID != "" || got.Found { // not a governed write: no connector
		t.Errorf("a capability with no connector: %+v", got)
	}
	if got := q(tenantA, capGov); got.ConnectorID != connector || got.Found {
		t.Errorf("a governed write with no record: %+v", got)
	}
	w.qualify(tenantA, "B", time.Hour)
	got := q(tenantA, capGov)
	if !got.Found || got.Tier != "B" || !got.ValidUntil.After(w.clk.Now()) {
		t.Errorf("a record in force: %+v", got)
	}
	if other := q(tenantB, capGov); other.Found {
		t.Errorf("another tenant's record leaked: %+v", other)
	}
	w.clk.Advance(2 * time.Hour)
	if got := q(tenantA, capGov); !got.Found || got.ValidUntil.After(w.clk.Now()) { // found, and over: the caller says EXPIRED
		t.Errorf("a record that ended: %+v", got)
	}
}

// UI-08 slice 2 (REQ-UI-003): the capabilities screen lists the capabilities the loaded pack declares, with the pack's own words, never a prohibited one, in a fixed order.
func TestThePackListsItsCapabilitiesWithItsOwnWordsAndNeverAProhibitedOne(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "..", "..", "packs")
	pack, err := modesource.LoadPackFacts(dir, "fintech/manifest.v3.json", 1<<22)
	if err != nil {
		t.Fatal(err)
	}
	l, ok := pack.(modesource.Lister)
	if !ok {
		t.Fatal("the pack facts cannot list the capabilities")
	}
	list := l.Capabilities()
	if len(list) == 0 {
		t.Fatal("no capability listed")
	}
	for i, c := range list {
		if c.ID == "" || c.Label == "" || pack.IsProhibited(c.ID) || !pack.Registered(c.ID) {
			t.Errorf("%d: %+v is empty, prohibited or not registered", i, c)
		}
		if i > 0 && list[i-1].ID >= c.ID {
			t.Errorf("the list is not in order and unique at %d", i)
		}
	}
}
