package main

// Proves that a pack's prohibition over a field of the sealed row of an evidence entity is fail-closed through the real policy engine: the same value passes; a different value, a field the
// row does not give, and a row with no value all refuse (A1391, A1392; REQ-TRU-004, REQ-CAP-006; INV-16, INV-19). The entity comes from the pack's own dotted variable, so nothing here names
// an industry or a pack (INV-14). Everything is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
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

func TestOnlyAPackThatNamesADottedVariableOfAnEntityIsServedThatEntityAsAScalar(t *testing.T) {
	_, reg, _ := packInputsFixture(t)
	served := map[string][]string{}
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
			served[rp.ref] = append(served[rp.ref], name)
		}
	}
	if len(served[realPacks[0].ref]) != 0 {
		t.Errorf("the first pack names no dotted variable of an entity, yet serves %v: a pack whose rules read none is served none (byte-identical for a single-pack tenant)", served[realPacks[0].ref])
	}
	if len(served[realPacks[1].ref]) != 1 {
		t.Errorf("the second pack serves %v; want exactly the one entity its rule reads", served[realPacks[1].ref])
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

type admFake struct{}

func (admFake) AdmittedAt(context.Context, string, string, int) (int64, error) { return 5, nil }

// scalarFacts gives the variables the rules ask by name: the slot variables from the table, the one dotted variable as the case says. An entity is never given: the rule must not read one.
type scalarFacts struct {
	slots  map[string]predicate.Value
	dotted string
	value  predicate.Value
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
		} `json:"rules"`
	}
	if err := json.Unmarshal(doc.Policy, &rules); err != nil || len(rules.Rules) == 0 || len(rules.Rules[0].AppliesTo) == 0 {
		t.Fatalf("the pack's rules: %v", err)
	}
	target := rules.Rules[0].AppliesTo[0]
	entities, err := scalarEntitiesFromPack(parts.Pack, nil)
	if err != nil || len(entities) != 1 {
		t.Fatalf("the pack serves %v, %v", entities, err)
	}
	var dotted string
	for name := range doc.Variables {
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
		facts := scalarFacts{t: t, dotted: dotted, value: tc.have, slots: map[string]predicate.Value{"subject_resource": predicate.Ref("res_1"), wanted: same}}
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
