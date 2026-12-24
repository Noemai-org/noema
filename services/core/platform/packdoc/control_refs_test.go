package packdoc_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func firstRule(d map[string]any) map[string]any {
	return d["policy"].(map[string]any)["rules"].([]any)[0].(map[string]any)
}

func tag(refs any) func(map[string]any) {
	return func(d map[string]any) { firstRule(d)["control_refs"] = refs }
}

// PCK-06 (REQ-AUD-003): pack.v3 lets a policy rule carry control_refs. The view has no such member, and a tag changes nothing the core may do, so the pack is read and the view is the one it has
// without the tag. SYNTHETIC values.
func TestPCK06APackWhoseRuleCarriesControlRefsIsReadAndTheViewIsUnchanged(t *testing.T) {
	refs := []any{"SYNTHETIC internal control 1", "SYNTHETIC policy, section 2"}
	plain, err := packdoc.Decode(edited(t, func(map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	tagged, err := packdoc.Decode(edited(t, tag(refs)))
	if err != nil {
		t.Fatalf("a pack whose rule carries control_refs must be read: %v", err)
	}
	if !reflect.DeepEqual(plain, tagged) {
		t.Error("the tag changed the view")
	}
	var d map[string]any // the real pack, with its governed writes
	if err := json.Unmarshal(realPack(t), &d); err != nil {
		t.Fatal(err)
	}
	tag(refs)(d)
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, wantIDs, err := packdoc.DecodeGoverned(realPack(t))
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, gotIDs, err := packdoc.DecodeGoverned(raw)
	if err != nil || !reflect.DeepEqual(wantDoc, gotDoc) || !reflect.DeepEqual(wantIDs, gotIDs) {
		t.Errorf("the governed view: err %v, same view %t, same ids %t", err, reflect.DeepEqual(wantDoc, gotDoc), reflect.DeepEqual(wantIDs, gotIDs))
	}
}

func TestPCK06OnlyControlRefsIsLeftOutOfARule(t *testing.T) {
	for name, change := range map[string]func(map[string]any){
		"an unknown rule member":      func(d map[string]any) { firstRule(d)["surprise"] = true },
		"a compliance claim":          func(d map[string]any) { firstRule(d)["complies_with"] = []any{"one"} },
		"control_refs not a list":     tag("one"),
		"a reference not a string":    tag([]any{1}),
		"two references the same":     tag([]any{"one", "one"}),
		"no reference":                tag([]any{}),
		"control_refs on the policy":  func(d map[string]any) { d["policy"].(map[string]any)["control_refs"] = []any{"one"} },
		"control_refs at the top":     func(d map[string]any) { d["control_refs"] = []any{"one"} },
		"a rule that is not a rule":   func(d map[string]any) { d["policy"].(map[string]any)["rules"].([]any)[0] = "one" },
		"a pack of major version one": func(d map[string]any) { d["schema_version"] = "1.0"; tag([]any{"one"})(d) },
	} {
		if _, err := packdoc.Decode(edited(t, change)); !errors.Is(err, packdoc.ErrDecode) {
			t.Errorf("%s: got %v, want ErrDecode", name, err)
		}
	}
}
