package policy_test

// PCK-06 (REQ-AUD-003, REQ-TRU-004; the bounds are ruled by A896): a policy rule may carry control_refs. The loader accepts the member, holds it to policy-rule.v2, and lets it change no decision:
// a reference is a tag, never a claim (AGENTS section 10). Every value here is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

func withRefs(rule, refs string) string {
	return strings.TrimSuffix(rule, "}") + `,"control_refs":` + refs + `}`
}

func refList(n, length int) string {
	out := make([]string, n)
	for i := range out {
		id := strconv.Itoa(i)
		out[i] = id + strings.Repeat("\u00e9", length-len(id)) // two bytes, one character: the bound counts characters
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func TestPCK06ARuleMayCarryControlRefsAndTheyChangeNoDecision(t *testing.T) {
	rules := []string{
		rule("deny", "HARD_PROHIBITION", "REJECT", "a", "x == 1", "DENIED", "AT_DECISION"),
		rule("allow", "DEFAULT", "PERMIT", "a", "true", "ALLOWED", "AT_DECISION"),
	}
	tagged := []string{withRefs(rules[0], `["SYNTHETIC internal control 1","SYNTHETIC policy, section 2"]`), withRefs(rules[1], refList(16, 120))}
	if _, err := policy.Parse(doc("p", "1", tagged...), vocab()); err != nil {
		t.Fatalf("a rule with control_refs inside the bounds must load: %v", err)
	}
	plainSet, taggedSet := must(policy.NewSet(active("p", "1", 100, rules...))), must(policy.NewSet(active("p", "1", 100, tagged...)))
	for _, x := range []int64{0, 1} {
		vars := map[string]predicate.Value{"x": predicate.Int(x)}
		want, got := eval(t, plainSet, "a", 200, vars), eval(t, taggedSet, "a", 200, vars)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("x=%d: the tags changed the result: %+v, want %+v", x, got, want)
		}
	}
}

func TestPCK06ControlRefsOutsideTheContractRefuseTheDocument(t *testing.T) {
	good := rule("r", "DEFAULT", "PERMIT", "a", "true", "R", "AT_DECISION")
	for name, refs := range map[string]string{
		"null":                 `null`,
		"a string":             `"one"`,
		"an empty list":        `[]`,
		"an empty reference":   `[""]`,
		"a number":             `[1]`,
		"a null reference":     `[null]`,
		"an object":            `[{"standard":"one"}]`,
		"a repeat":             `["one","one"]`,
		"a line break":         `["one\ntwo"]`,
		"a carriage return":    `["one\rtwo"]`,
		"seventeen references": refList(17, 3),
		"a reference too long": refList(1, 121),
	} {
		if _, err := policy.Parse(doc("p", "1", withRefs(good, refs)), vocab()); !errors.Is(err, policy.ErrInvalidPolicy) {
			t.Errorf("%s: want ErrInvalidPolicy, got %v", name, err)
		}
	}
}
