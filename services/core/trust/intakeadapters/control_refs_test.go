package intakeadapters

import (
	"testing"
)

// PCK-06 (REQ-AUD-003): the policy book the core starts with loads from the shipped pack when its rules carry control_refs, and still refuses a reference outside the contract. SYNTHETIC values.
func TestPCK06ThePolicyBookLoadsFromAPackWhoseRulesCarryControlRefs(t *testing.T) {
	tagged := func(refs ...any) []byte {
		return variantPack(t, "9.9", func(rules []any) []any {
			for _, r := range rules {
				r.(map[string]any)["control_refs"] = refs
			}
			return rules
		})
	}
	if _, err := LoadPolicyBook(tagged("SYNTHETIC internal control 1")); err != nil {
		t.Fatalf("a pack whose rules carry control_refs must load: %v", err)
	}
	if _, err := LoadPolicyBook(tagged("two\nlines")); err == nil {
		t.Fatal("a reference with a line break must refuse the pack")
	}
}
