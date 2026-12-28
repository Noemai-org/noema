package contracts_test

// CON-09 (N3, A828, A889) / OD-P-151, REQ-TRU-008, INV-12: the delegation members `actor_kind`, `delegation_ref` and `assurance` are optional and absent until Mode 2
// fills them, and "an absent `actor_kind` is never read as HUMAN: absent means unspecified, and no rule may treat it as a person". The generated types are the one place
// that holds this for every reader, so it is pinned here: an absent member decodes to nil, is not written back, and no non-generated code assigns HUMAN as a default.
// All fixtures are SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

var delegationMembers = []string{"ActorKind", "DelegationRef", "Assurance"}
var delegationKeys = []string{"actor_kind", "delegation_ref", "assurance"}

// carrier is one contract that carries the three members: the folder of its fixtures, a constructor for its Go type, and the struct that holds the members
// (the type itself, or the sealed principal of an intent object).
type carrier struct {
	folder string
	newVal func() any
	holder func(v reflect.Value) reflect.Value
}

var carriers = []carrier{
	{"decision-record.v3", func() any { return new(contracts.DecisionRecordV3) }, func(v reflect.Value) reflect.Value { return v }},
	{"decision-grant.v2", func() any { return new(contracts.DecisionGrantV2) }, func(v reflect.Value) reflect.Value { return v }},
	{"confirmation-event.v2", func() any { return new(contracts.ConfirmationEventV2) }, func(v reflect.Value) reflect.Value { return v }},
	{"intent-object.v4", func() any { return new(contracts.IntentObjectV4) }, func(v reflect.Value) reflect.Value { return v.FieldByName("Principal") }},
}

func validFixtures(t *testing.T, folder string) map[string][]byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(fixtures, "valid", folder, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no valid fixtures for %s: %v", folder, err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = b
	}
	return out
}

func has(doc []byte, key string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(doc, &m) != nil {
		return false
	}
	if p, ok := m["principal"]; ok {
		var pm map[string]json.RawMessage
		if json.Unmarshal(p, &pm) == nil {
			if _, ok := pm[key]; ok {
				return true
			}
		}
	}
	_, ok := m[key]
	return ok
}

// A document with a member absent decodes with that member nil (never HUMAN, never a zero value), and the type does not write it back: an absent member stays absent
// through a round trip, so no hash or signature over the document changes (OD-P-151, "nullable means optional and absent").
func TestAnAbsentDelegationMemberDecodesToNilAndStaysAbsent(t *testing.T) {
	sawAbsent, sawPresent := 0, 0
	for _, c := range carriers {
		for name, doc := range validFixtures(t, c.folder) {
			t.Run(c.folder+"/"+name, func(t *testing.T) {
				v := c.newVal()
				if err := json.Unmarshal(doc, v); err != nil {
					t.Fatalf("decode: %v", err)
				}
				holder := c.holder(reflect.ValueOf(v).Elem())
				out, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				for i, field := range delegationMembers {
					f := holder.FieldByName(field)
					if !f.IsValid() {
						t.Fatalf("%s has no field %s", c.folder, field)
					}
					if has(doc, delegationKeys[i]) {
						sawPresent++
						if f.IsNil() {
							t.Errorf("%s: %s is in the document and nil in the type", name, delegationKeys[i])
						}
						continue
					}
					sawAbsent++
					if !f.IsNil() {
						t.Errorf("%s: %s is absent from the document and %v in the type", name, delegationKeys[i], f.Elem())
					}
					if has(out, delegationKeys[i]) {
						t.Errorf("%s: %s is absent from the document and written by the type", name, delegationKeys[i])
					}
				}
			})
		}
	}
	if sawAbsent == 0 || sawPresent == 0 {
		t.Fatalf("the fixtures must cover both cases: %d absent, %d present", sawAbsent, sawPresent)
	}
}

// A member that is present as JSON null is refused, not read as absent (a null in a hashed or signed document changes its canonical form, A889).
func TestANullDelegationMemberIsRefused(t *testing.T) {
	for _, c := range carriers {
		docs := validFixtures(t, c.folder)
		var base []byte
		for _, d := range docs {
			if !has(d, "actor_kind") {
				base = d
				break
			}
		}
		if base == nil {
			t.Fatalf("%s has no fixture without actor_kind", c.folder)
		}
		for _, key := range delegationKeys {
			t.Run(c.folder+"/"+key, func(t *testing.T) {
				var m map[string]any
				if err := json.Unmarshal(base, &m); err != nil {
					t.Fatal(err)
				}
				target := m
				if p, ok := m["principal"].(map[string]any); ok {
					target = p
				}
				target[key] = nil
				doc, _ := json.Marshal(m)
				if err := json.Unmarshal(doc, c.newVal()); err == nil {
					t.Fatalf("a null %s was accepted", key)
				}
			})
		}
	}
}

// No code outside the generated types and the tests uses the value HUMAN except to compare with it: a line that names the constant or the string "HUMAN" and is not a
// comparison (== or !=, or a case) is a finding, because the only way to give an absent actor_kind that value is to assign it. The N2 rule "anything but HUMAN is not
// an approver" is a comparison and is allowed.
func TestNoCodeDefaultsAnAbsentActorKindToHuman(t *testing.T) {
	names := regexp.MustCompile(`EnumsV2ActorKindHUMAN|"HUMAN"`)
	compares := regexp.MustCompile(`(==|!=)\s*[\w."]*HUMAN|HUMAN"?\s*(==|!=)|^\s*case\b`)
	root := filepath.Join("..", "..") // services/core
	var hits []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_gen.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if names.MatchString(line) && !compares.MatchString(line) {
				hits = append(hits, path+":"+strconv.Itoa(i+1))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("the value HUMAN is used other than in a comparison at %v: absent means unspecified, never a person (OD-P-151)", hits)
	}
}
