package main

// UND-GW1, A1361 (REQ-INT-001, REQ-INT-002, REQ-TRU-016, REQ-CTX-003; INV-02, INV-12, INV-14, INV-16; AGENT-09, AGENT-13): the Understanding half of one tenant bound to two REAL packs. Each pack
// gets its own schema gate, required slots, reconciliation rule set and evidence mapping, built from the bytes the set verified, and the conversation's declared pack_ref chooses between them
// for the session's tenant only. No database; the packs are the files on main. SYNTHETIC tenants.

import (
	"errors"
	"strings"
	"testing"

	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// realSet is the pack set of one tenant: the real first and acct packs, each under its own manifest.
func realSet(t *testing.T) packset.Set { return realSetBoundTo(t, "") }

// realSetBoundTo is realSet with each pack bound to the locale (none when it is empty).
func realSetBoundTo(t *testing.T, locale string) packset.Set {
	t.Helper()
	root, manifests, hashes := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	var b []packset.Binding
	var v []packset.Verified
	for _, rp := range realPacks {
		ver, err := l.Load(rp.ref)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, packset.Binding{Ref: rp.ref, ManifestSHA256: hashes[rp.ref], Locale: locale})
		v = append(v, ver)
	}
	set, err := packset.Resolve(b, v)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// The first of the two real packs, by the ref the shared fixture gives it (its vertical is the one that carries money).
var (
	firstSet  = realPacks[0].ref
	firstFull = firstSet + ".0.0"
	firstNext = strings.Replace(firstSet, "@1", "@2", 1)
)

var testPackLimits = packBuildLimits{MaxBytes: 1 << 20, MaxDepth: 64, GateBytes: 1 << 20}

func TestEachBoundPackGetsItsOwnGateRequiredSlotsRuleSetAndMapping(t *testing.T) {
	set := realSet(t)
	got := map[string]packParts{}
	for _, ref := range set.Refs() {
		p, err := loadPackParts(set, ref, testPackLimits, nil)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		got[ref] = p
	}
	first, acct := got[firstSet], got["acct@1"]
	if first.Ref != firstFull || acct.Ref != "acct@1.0.0" {
		t.Fatalf("the full refs are %q and %q", first.Ref, acct.Ref)
	}
	if first.RuleSet == acct.RuleSet || first.Mapping == acct.Mapping || first.Gate == acct.Gate {
		t.Fatal("two packs share a rule set, a mapping or a gate")
	}
	if _, ok := acct.Required.RequiredSlots("acct.contact_channel.update"); !ok {
		t.Error("the acct pack's own required slots do not describe its own node")
	}
	if _, ok := first.Required.RequiredSlots("acct.contact_channel.update"); ok {
		t.Error("the first pack's required slots describe the acct pack's node")
	}
	if acct.Mapping.RuleSet() != "acct.recon.rules@1" || first.Mapping.RuleSet() == acct.Mapping.RuleSet() {
		t.Errorf("rule sets: acct %q first %q", acct.Mapping.RuleSet(), first.Mapping.RuleSet())
	}
}

func TestAPackWhoseSetRefDisagreesWithItsOwnReferenceIsRefused(t *testing.T) {
	set := realSet(t)
	if _, err := loadPackParts(set, firstNext, testPackLimits, nil); err == nil {
		t.Fatal("a ref the set does not hold was built")
	}
	// the pack file's version must be of the set ref's major: the first pack holds the 1.x.y pack
	p, err := loadPackParts(set, firstSet, testPackLimits, nil)
	if err != nil || p.SetRef != firstSet {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestTheRegistryChoosesTheDeclaredPackOfTheSessionsTenantOnly(t *testing.T) {
	set := realSet(t)
	reg := newPackRegistry(packParts{Ref: "legacy@1.0.0", Required: fixedRequiredNone{}})
	if err := reg.bind(map[string]packset.Set{"ten_two": set}, testPackLimits, nil, func(tenant string, p packParts) (tenantPack, error) { return tenantPack{Parts: p}, nil }); err != nil {
		t.Fatal(err)
	}
	for declared, want := range map[string]string{firstFull: firstFull, "acct@1.0.0": "acct@1.0.0"} {
		p, err := reg.Select("ten_two", declared)
		if err != nil || p.Ref != want {
			t.Errorf("%s: %q %v", declared, p.Ref, err)
		}
	}
	for name, declared := range map[string]string{"none, two bound": "", "unknown vertical": "zzz@1.0.0", "another version": firstSet + ".0.1", "legacy ref": "legacy@1.0.0", "set ref form": firstSet} {
		if _, err := reg.Select("ten_two", declared); !errors.Is(err, interpreterport.ErrPackRef) {
			t.Errorf("%s: %v, want ErrPackRef", name, err)
		}
	}
	if p, err := reg.Select("ten_legacy", ""); err != nil || p.Ref != "legacy@1.0.0" {
		t.Errorf("a tenant with no set gets the one pack: %q %v", p.Ref, err)
	}
	if _, err := reg.Select("ten_legacy", "acct@1.0.0"); !errors.Is(err, interpreterport.ErrPackRef) {
		t.Errorf("a tenant with no set was served another pack: %v", err)
	}
}

func TestATenantBoundToOnePackNeedsNoDeclarationAndOnlyThatPackIsSelectable(t *testing.T) {
	set := realSet(t)
	reg := newPackRegistry(packParts{Ref: "legacy@1.0.0", Required: fixedRequiredNone{}})
	one := soloSet(t, set, firstSet)
	if err := reg.bind(map[string]packset.Set{"ten_one": one}, testPackLimits, nil, func(tenant string, p packParts) (tenantPack, error) { return tenantPack{Parts: p}, nil }); err != nil {
		t.Fatal(err)
	}
	if p, err := reg.Select("ten_one", ""); err != nil || p.Ref != firstFull {
		t.Fatalf("%q %v", p.Ref, err)
	}
	if _, err := reg.Select("ten_one", "acct@1.0.0"); !errors.Is(err, interpreterport.ErrPackRef) {
		t.Fatalf("a pack the tenant is not bound to: %v", err)
	}
}

type fixedRequiredNone struct{}

func (fixedRequiredNone) RequiredSlots(string) ([]string, bool) { return nil, false }

// soloSet is a set of one of the real packs.
func soloSet(t *testing.T, full packset.Set, ref string) packset.Set {
	t.Helper()
	members := map[string][]byte{}
	for _, name := range []string{"pack", "evidence_mapping", "recon_rules", "evidence_mapping_id", "recon_rule_set_id"} {
		if b, ok := full.Member(ref, name); ok {
			members[name] = b
		}
	}
	hash := ""
	for _, l := range full.Loaded() {
		if l.Ref == ref {
			hash = l.ManifestSHA256
		}
	}
	s, err := packset.Resolve([]packset.Binding{{Ref: ref, ManifestSHA256: hash}}, []packset.Verified{{Ref: ref, ManifestSHA256: hash, Members: members}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
