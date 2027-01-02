package sandbox

import (
	"errors"
	"reflect"
	"testing"
)

// DPT-02 (REQ-DPT-002; v4.3 section 7.2 and 8.3; E28). The validator names the missing section, and a text field no class covers fails; nothing is stripped.
func full() map[string]any {
	return map[string]any{
		"meaning": map[string]any{"name": "reverse_debit"}, "authority": map[string]any{}, "target": map[string]any{}, "values": map[string]any{"fields": []any{"amount_minor"}},
		"consequence": map[string]any{}, "yes": map[string]any{}, "effect": map[string]any{}, "acting": map[string]any{}, "proof": map[string]any{},
		"text": map[string]any{"classes": map[string]any{"amount_minor": "action_value"}},
	}
}

func TestACompleteContractPasses(t *testing.T) {
	if r := ValidateOperationContract(full()); !r.OK || len(r.Missing) != 0 || len(r.Unclassified) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestEachMissingSectionIsNamedInOrder(t *testing.T) {
	for _, s := range ContractSections() {
		d := full()
		delete(d, s)
		r := ValidateOperationContract(d)
		if r.OK || !reflect.DeepEqual(r.Missing, []string{s}) {
			t.Errorf("without %s: %+v", s, r)
		}
	}
	d := full()
	delete(d, "proof")
	delete(d, "meaning")
	if r := ValidateOperationContract(d); !reflect.DeepEqual(r.Missing, []string{"meaning", "proof"}) {
		t.Fatalf("canonical order, got %v", r.Missing)
	}
}

func TestTheTenSectionsAreTheOnesV43Names(t *testing.T) {
	want := []string{"meaning", "authority", "target", "values", "consequence", "yes", "effect", "acting", "proof", "text"}
	if !reflect.DeepEqual(ContractSections(), want) {
		t.Fatalf("%v", ContractSections())
	}
}

func TestTextClassificationFailsClosedAndNothingIsStripped(t *testing.T) {
	d := full()
	d["values"] = map[string]any{"fields": []any{"amount_minor", "note"}}
	before := deepCopy(d)
	r := ValidateOperationContract(d)
	if r.OK || !reflect.DeepEqual(r.Unclassified, []string{"note"}) {
		t.Fatalf("%+v", r)
	}
	if !reflect.DeepEqual(d, before) {
		t.Fatal("the validator must not change its input")
	}
	d2 := full()
	d2["text"] = map[string]any{"classes": map[string]any{"amount_minor": "free_for_all"}}
	if r := ValidateOperationContract(d2); r.OK || !reflect.DeepEqual(r.BadClass, []string{"amount_minor"}) {
		t.Fatalf("an unknown class must fail: %+v", r)
	}
	for _, c := range []string{"action_value", "annotation", "display", "external_content"} {
		d3 := full()
		d3["text"] = map[string]any{"classes": map[string]any{"amount_minor": c}}
		if r := ValidateOperationContract(d3); !r.OK {
			t.Errorf("class %s must be accepted: %+v", c, r)
		}
	}
}

func TestANonObjectIsRefused(t *testing.T) {
	if _, err := ParseContract([]byte(`[]`)); !errors.Is(err, ErrNotAnObject) {
		t.Fatal("array")
	}
	if _, err := ParseContract([]byte(`{"a":1,"a":2}`)); err == nil {
		t.Fatal("a repeated member must be refused")
	}
}

func deepCopy(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		switch x := v.(type) {
		case map[string]any:
			out[k] = deepCopy(x)
		case []any:
			out[k] = append([]any(nil), x...)
		default:
			out[k] = v
		}
	}
	return out
}
