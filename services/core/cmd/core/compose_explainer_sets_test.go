package main

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	setsLimits       = `{"schema_version":"1.0","pack_id":"one","label":"SYNTHETIC","max_unmasked_digit_run":4}`
	setsHashOne      = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	setsHashTwo      = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	setsForbiddenOne = `["(?i)\\bone forbidden\\b"]`
	setsForbiddenTwo = `["(?i)\\btwo forbidden\\b"]`
)

func setOf(t *testing.T, packs ...packset.Verified) packset.Set {
	t.Helper()
	var bindings []packset.Binding
	for _, p := range packs {
		bindings = append(bindings, packset.Binding{Ref: p.Ref, ManifestSHA256: p.ManifestSHA256})
	}
	s, err := packset.Resolve(bindings, packs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func packWithTemplates(ref, hash, templates, forbidden string, limits bool) packset.Verified {
	m := map[string][]byte{"pack": []byte(`{}`)}
	if templates != "" {
		m["explanation:x/templates/en-NG.json"] = []byte(templates)
	}
	if forbidden != "" {
		m["explanation:x/templates/en-NG.forbidden.json"] = []byte(forbidden)
	}
	if limits {
		m["limits:x/limits/masking_limits.json"] = []byte(setsLimits)
	}
	return packset.Verified{Ref: ref, ManifestSHA256: hash, Members: m}
}

// A1538 (REQ-EXP-001, INV-14): the explainer reads the templates of every pack of the tenants' sets, each through the verified load, merged by locale. A pack that pins none adds none.
func TestTheExplainerReadsTheTemplatesOfEveryPackOfTheSetsMergedByLocale(t *testing.T) {
	one := packWithTemplates("one@1", setsHashOne, `{"one.out/CLASS": "Text one."}`, setsForbiddenOne, true)
	two := packWithTemplates("two@1", setsHashTwo, `{"two.out/CLASS": "Text two."}`, setsForbiddenTwo, true)
	none := packWithTemplates("three@1", "sha256:3333333333333333333333333333333333333333333333333333333333333333", "", "", false)
	tpl, forbidden, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, one, two, none), "ten_b": setOf(t, one)})
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	if got := tpl.Locales(); len(got) != 1 || got[0] != "en-NG" {
		t.Fatalf("locales %v", got)
	}
	if len(forbidden["en-NG"]) != 2 {
		t.Fatalf("the forbidden lists are not the union of both packs: %v", forbidden)
	}
}

func TestAKeyTwoPacksHoldIsRefusedAtLoad(t *testing.T) {
	one := packWithTemplates("one@1", setsHashOne, `{"same.out/CLASS": "Text one."}`, setsForbiddenOne, true)
	two := packWithTemplates("two@1", setsHashTwo, `{"same.out/CLASS": "Text two."}`, setsForbiddenTwo, true)
	if _, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, one, two)}); err == nil {
		t.Fatal("a key two packs hold was merged")
	}
}

func TestALocaleWithNoForbiddenListFailsClosed(t *testing.T) {
	noList := packWithTemplates("one@1", setsHashOne, `{"one.out/CLASS": "Text one."}`, "", true)
	if _, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, noList)}); err == nil {
		t.Fatal("a locale with no forbidden list was served")
	}
}

// A1561 (REQ-EXP-001, INV-14): the masking limit is one value for the whole loaded set. A pack with templates and no limits file is served when another loaded pack holds the one limit; the set with none is refused, as is a set whose
// packs hold two that differ. No default is supplied.
func TestTheMaskingLimitIsOneFileAcrossTheLoadedSet(t *testing.T) {
	templatesOnly := packWithTemplates("one@1", setsHashOne, `{"one.out/CLASS": "Text one."}`, setsForbiddenOne, false)
	holder := packWithTemplates("two@1", setsHashTwo, `{"two.out/CLASS": "Text two."}`, setsForbiddenTwo, true)
	if _, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, templatesOnly, holder)}); err != nil {
		t.Fatalf("a pack with templates and no limits file was refused though the set holds one limit: %v", err)
	}
	if _, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, templatesOnly)}); err == nil {
		t.Fatal("a set with no masking limit anywhere was served")
	}
	other := packWithTemplates("three@1", "sha256:3333333333333333333333333333333333333333333333333333333333333333", `{"three.out/CLASS": "Text three."}`, setsForbiddenOne, true)
	other.Members["limits:x/limits/masking_limits.json"] = []byte(`{"schema_version":"1.0","pack_id":"three","label":"SYNTHETIC","max_unmasked_digit_run":5}`)
	if _, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, holder, other)}); err == nil {
		t.Fatal("two masking limits that differ were served")
	}
}

func TestOneRefWithTwoManifestsAcrossTenantsIsRefused(t *testing.T) {
	a := packWithTemplates("one@1", setsHashOne, `{"one.out/CLASS": "Text one."}`, setsForbiddenOne, true)
	b := packWithTemplates("one@1", setsHashTwo, `{"one.out/CLASS": "Text one."}`, setsForbiddenOne, true)
	_, _, err := templatesFromSets(map[string]packset.Set{"ten_a": setOf(t, a), "ten_b": setOf(t, b)})
	if err == nil || strings.Contains(err.Error(), "one forbidden") {
		t.Fatalf("one ref under two manifests was served, or the error carries a value: %v", err)
	}
}

func TestEveryLoadedPacksExplanationFilesAreMembersOfItsVerifiedSet(t *testing.T) {
	members := membersOfExplanation(map[string][]byte{"acct/templates/en-NG.json": []byte(`{}`)})
	if _, ok := members["explanation:acct/templates/en-NG.json"]; !ok || len(members) != 1 {
		t.Fatalf("members %v", members)
	}
}
