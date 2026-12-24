package main

// Proves that a pack's prohibition over a field of the sealed row of an evidence entity is fail-closed through the real policy engine: the same value passes; a different value, a field the
// row does not give, and a row with no value all refuse (A1391, A1392; REQ-TRU-004, REQ-CAP-006; INV-16, INV-19). The entity comes from the pack's own dotted variable, so nothing here names
// an industry or a pack (INV-14). Everything is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

// fixturePack is a neutral SYNTHETIC pack document: one evidence entity, and the variables the pack declares (A1441: the subject of this test is a fixture, never a real pack).
func scalarFixturePack(t *testing.T, variables map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"pack_id":              "synth",
		"evidence_descriptors": []any{map[string]any{"entity": "thing", "source": "synth.src.one"}},
		"predicate_variables":  variables,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A1441 (keeps the rule of A1391, A1392): only a pack that names a dotted variable of an entity is served that entity as a scalar; a pack that names none is served none, so a pack whose rules
// read none builds exactly as before. The subject is a pair of fixture packs: one names no dotted variable, one names one.
func TestOnlyAPackThatNamesADottedVariableOfAnEntityIsServedThatEntityAsAScalar(t *testing.T) {
	enum := map[string]any{"type": "Enum", "values": []string{"A", "B"}}
	none, err := scalarEntitiesFromPack(scalarFixturePack(t, map[string]any{"subject_resource": map[string]any{"type": "Reference"}, "thing_state": enum}), nil)
	if err != nil || len(none) != 0 {
		t.Errorf("a pack that names no dotted variable of an entity is served %v (%v); want none", none, err)
	}
	one, err := scalarEntitiesFromPack(scalarFixturePack(t, map[string]any{"subject_resource": map[string]any{"type": "Reference"}, "thing.state": enum}), nil)
	if err != nil || len(one) != 1 {
		t.Fatalf("a pack that names one dotted variable of an entity is served %v (%v); want exactly that entity", one, err)
	}
	if spec := one["thing"]; spec.Source != "synth.src.one" || spec.ScopePrefix != "synth.thing:" {
		t.Errorf("entity thing has the spec %+v; want the pack's source and the prefix <pack>.<entity>:", spec)
	}
	_, reg, _ := packInputsFixture(t)
	for _, rp := range realPacks {
		parts, ok := reg.PartsOfSetRef("ten_aa", rp.ref)
		if !ok {
			t.Fatalf("%s: no parts", rp.ref)
		}
		got, err := scalarEntitiesFromPack(parts.Pack, nil)
		if err != nil {
			t.Fatalf("%s: %v", rp.ref, err)
		}
		for name, spec := range got {
			if spec.Source == "" || !strings.HasSuffix(spec.ScopePrefix, "."+name+":") {
				t.Errorf("%s: entity %s has the spec %+v; want the pack's source and the prefix <pack>.<entity>:", rp.ref, name, spec)
			}
		}
	}
}

func TestAScalarEntityIsNeverAListEntityToo(t *testing.T) {
	_, reg, _ := packInputsFixture(t)
	parts, _ := reg.PartsOfSetRef("ten_aa", realPacks[1].ref)
	got, err := scalarEntitiesFromPack(parts.Pack, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	var name string
	for n := range got {
		name = n
	}
	again, err := scalarEntitiesFromPack(parts.Pack, map[string]intakesources.ListSpec{name: {Source: "x", ScopePrefix: "y:"}})
	if err != nil || len(again) != 0 {
		t.Errorf("an entity the mapping lists is served as a list and not as a scalar: got %v, %v", again, err)
	}
}

type pubFake struct{ hash string }

func (p pubFake) Published(context.Context, string, string) ([]policystore.Publication, error) {
	return []policystore.Publication{{Version: "1.0", PublishedAt: 1, DocumentHash: p.hash}}, nil
}

// versionedPub publishes the pack's own policy version, whatever it is.
type versionedPub struct{ version, hash string }

func (p versionedPub) Published(context.Context, string, string) ([]policystore.Publication, error) {
	return []policystore.Publication{{Version: p.version, PublishedAt: 1, DocumentHash: p.hash}}, nil
}

type admFake struct{}

func (admFake) AdmittedAt(context.Context, string, string, int) (int64, error) { return 5, nil }

// scalarFacts gives the variables the rules ask by name: the slot variables from the table, the one dotted variable as the case says. An entity is never given: the rule must not read one.
type scalarFacts struct {
	slots  map[string]predicate.Value
	dotted string
	value  predicate.Value
	// others is the value of each other scalar of the served entity that a rule of the pack reads: one at which no CONFIRM rule of the pack holds, so the prohibition under test is the only thing that decides (A1565).
	others map[string]predicate.Value
	t      *testing.T
}

func (f scalarFacts) PolicyFacts(_ context.Context, _ intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	if len(need.Entities) != 0 {
		f.t.Errorf("the rule reads the entities %v: it must read the scalar and no list", need.Entities)
	}
	out := intakeadapters.FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for _, name := range need.Variables {
		if name == f.dotted {
			out.Variables[name] = f.value
			continue
		}
		v, ok := f.slots[name]
		if !ok {
			v, ok = f.others[name]
		}
		if !ok {
			f.t.Fatalf("the rule asked for the variable %s, which the test does not give", name)
		}
		out.Variables[name] = v
	}
	return out, nil
}

func TestTheProhibitionRefusesNoValueAnotherValueAndAnythingButTheSameValue(t *testing.T) {
	_, reg, _ := packInputsFixture(t)
	parts, _ := reg.PartsOfSetRef("ten_aa", realPacks[1].ref)
	var doc struct {
		Policy json.RawMessage `json:"policy"`
		Nodes  []struct {
			ID    string `json:"node_id"`
			Slots []struct {
				Name  string   `json:"name"`
				Type  string   `json:"type"`
				Vocab []string `json:"vocabulary"`
			} `json:"slots"`
		} `json:"intent_nodes"`
		Variables map[string]struct {
			Type   string   `json:"type"`
			Values []string `json:"values"`
		} `json:"predicate_variables"`
	}
	if err := json.Unmarshal(parts.Pack, &doc); err != nil {
		t.Fatal(err)
	}
	var rules struct {
		Rules []struct {
			AppliesTo []string `json:"applies_to"`
			Effect    string   `json:"effect"`
			Condition string   `json:"condition"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(doc.Policy, &rules); err != nil || len(rules.Rules) == 0 || len(rules.Rules[0].AppliesTo) == 0 {
		t.Fatalf("the pack's rules: %v", err)
	}
	target := rules.Rules[0].AppliesTo[0]
	others := map[string]predicate.Value{} // A1565: a scalar a CONFIRM rule reads is given a value at which that rule does not hold; the prohibition under test then decides alone
	for _, r := range rules.Rules {
		if variable, want, ok := strings.Cut(r.Condition, " == '"); ok && r.Effect == "CONFIRM" {
			for _, v := range doc.Variables[variable].Values {
				if v != strings.TrimSuffix(want, "'") {
					others[variable] = predicate.Enum(v)
				}
			}
		}
	}
	entities, err := scalarEntitiesFromPack(parts.Pack, nil)
	if err != nil || len(entities) != 1 {
		t.Fatalf("the pack serves %v, %v", entities, err)
	}
	var dotted string
	for name := range doc.Variables {
		if _, isConfirm := others[name]; isConfirm {
			continue
		}
		for e := range entities {
			if strings.HasPrefix(name, e+".") && strings.Contains(string(doc.Policy), name) { // the one the pack's policy reads; the pack also declares others for its conditions
				dotted = name
			}
		}
	}
	if dotted == "" {
		t.Fatal("the pack declares no dotted variable of its served entity")
	}
	kinds := append([]string(nil), doc.Variables[dotted].Values...)
	sort.Strings(kinds)
	if len(kinds) < 2 {
		t.Fatalf("the variable %s has %v: the test needs two values", dotted, kinds)
	}
	var wanted string // the slot variable the dotted one is compared with: the Enum variable that has the same values
	for name, v := range doc.Variables {
		if v.Type == "Enum" && !strings.Contains(name, ".") {
			got := append([]string(nil), v.Values...)
			sort.Strings(got)
			if strings.Join(got, ",") == strings.Join(kinds, ",") {
				wanted = name
			}
		}
	}
	if wanted == "" {
		t.Fatal("no enum variable shares the dotted variable's values")
	}
	hash, err := policy.DocumentHash(doc.Policy)
	if err != nil {
		t.Fatal(err)
	}
	book, err := intakeadapters.LoadPolicyBook(parts.Pack)
	if err != nil {
		t.Fatal(err)
	}
	same, other := predicate.Enum(kinds[0]), predicate.Enum(kinds[1])
	for name, tc := range map[string]struct {
		have predicate.Value
		want string
	}{
		"the same value":                {same, "PERMIT"},
		"another value":                 {other, "REJECT"},
		"a field the row does not give": {predicate.Value{}, "REJECT"},
	} {
		facts := scalarFacts{t: t, dotted: dotted, value: tc.have, slots: map[string]predicate.Value{"subject_resource": predicate.Ref("res_1"), wanted: same}, others: others}
		p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: pubFake{hash}, Admissions: admFake{}, Facts: facts})
		if err != nil {
			t.Fatal(err)
		}
		node := doc.Nodes[0].ID
		got, err := p.Evaluate(context.Background(), intake.PolicyQuery{TenantID: "ten_aa", IntentID: "int_1", IntentVersion: 1, Now: 10, CapabilityID: target, IntentNode: node, SnapshotID: "evs_s1"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got.Effect) != tc.want {
			t.Errorf("%s: effect %s (%s), want %s", name, got.Effect, got.ReasonCode, tc.want)
		}
	}
}

// refusalFacts gives the one dotted variable the case says and a reference for any other variable a rule of the capability asks for. It never gives an entity.
type refusalFacts struct {
	dotted string
	value  predicate.Value
	t      *testing.T
}

func (f refusalFacts) PolicyFacts(_ context.Context, _ intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	if len(need.Entities) != 0 {
		f.t.Errorf("the rules read the entities %v: they must read the scalar and no list", need.Entities)
	}
	out := intakeadapters.FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for _, name := range need.Variables {
		if name == f.dotted {
			out.Variables[name] = f.value
		} else {
			out.Variables[name] = predicate.Ref("res_1")
		}
	}
	return out, nil
}

var notEqualLiteral = regexp.MustCompile(`^([A-Za-z_]+\.[A-Za-z_]+) != '([^']+)'$`)

// A1441 (BEN-STATE-0952; REQ-TRU-004, REQ-CAP-006; INV-16, INV-19): a REJECT rule of a real pack that says `<entity>.<field> != 'V'` over a scalar the pack is served refuses when the field is any value
// but V and when the row gives none (a missing row is never V), and does not refuse at V. At least one real pack carries such a rule, and each of its capabilities is then permitted at V by the
// pack's own permit rule. Nothing names an industry or a pack: the rule, the variable, the value and the capability come from the pack (INV-14).
func TestARejectRuleOverAScalarRefusesAnythingButItsValueAndNoValue(t *testing.T) {
	_, reg, _ := packInputsFixture(t)
	var proved int
	for _, rp := range realPacks {
		parts, _ := reg.PartsOfSetRef("ten_aa", rp.ref)
		scalars, err := scalarEntitiesFromPack(parts.Pack, nil)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Policy json.RawMessage `json:"policy"`
			Nodes  []struct {
				ID string `json:"node_id"`
			} `json:"intent_nodes"`
		}
		var version struct {
			Policy struct {
				Version string `json:"version"`
			} `json:"policy"`
		}
		var declared struct {
			Variables map[string]struct {
				Values []string `json:"values"`
			} `json:"predicate_variables"`
		}
		if err := json.Unmarshal(parts.Pack, &declared); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(parts.Pack, &version); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(parts.Pack, &doc); err != nil {
			t.Fatal(err)
		}
		var rules struct {
			Rules []struct {
				ID        string   `json:"rule_id"`
				AppliesTo []string `json:"applies_to"`
				Condition string   `json:"condition"`
				Effect    string   `json:"effect"`
				Reason    string   `json:"reason_code"`
			} `json:"rules"`
		}
		if err := json.Unmarshal(doc.Policy, &rules); err != nil {
			t.Fatal(err)
		}
		hash, err := policy.DocumentHash(doc.Policy)
		if err != nil {
			t.Fatal(err)
		}
		book, err := intakeadapters.LoadPolicyBook(parts.Pack)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rules.Rules {
			m := notEqualLiteral.FindStringSubmatch(r.Condition)
			if r.Effect != "REJECT" || m == nil {
				continue
			}
			entity, _, _ := strings.Cut(m[1], ".")
			if _, served := scalars[entity]; !served || len(r.AppliesTo) == 0 {
				continue
			}
			proved++
			cases := map[string]struct {
				have   predicate.Value
				refuse bool
			}{"the value the rule allows": {predicate.Enum(m[2]), false}, "no value": {predicate.Value{}, true}}
			for _, v := range declared.Variables[m[1]].Values { // the other values the pack declares for the variable, if it declares any
				if v != m[2] {
					cases["the declared value "+v] = struct {
						have   predicate.Value
						refuse bool
					}{predicate.Enum(v), true}
				}
			}
			for name, tc := range cases {
				p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: versionedPub{version.Policy.Version, hash}, Admissions: admFake{}, Facts: refusalFacts{t: t, dotted: m[1], value: tc.have}})
				if err != nil {
					t.Fatal(err)
				}
				got, err := p.Evaluate(context.Background(), intake.PolicyQuery{TenantID: "ten_aa", IntentID: "int_1", IntentVersion: 1, Now: 10, CapabilityID: r.AppliesTo[0], IntentNode: doc.Nodes[0].ID, SnapshotID: "evs_s1"})
				if err != nil {
					t.Errorf("%s, %s: %v", r.ID, name, err)
					continue
				}
				if tc.refuse && (string(got.Effect) != "REJECT" || got.ReasonCode != r.Reason) {
					t.Errorf("%s, %s: effect %s (%s), want REJECT (%s)", r.ID, name, got.Effect, got.ReasonCode, r.Reason)
				}
				if !tc.refuse && string(got.Effect) != "PERMIT" {
					t.Errorf("%s, %s: effect %s (%s), want PERMIT", r.ID, name, got.Effect, got.ReasonCode)
				}
			}
		}
	}
	if proved < 1 {
		t.Errorf("%d real packs carry a REJECT rule that compares a scalar they are served with a value, want at least one (A1441)", proved)
	}
}
