package policy_test

// A1095 (INV-16): a variable a rule reads and the caller did not give makes the engine refuse. Without this, the language reads it as null, a prohibition such as
// `new_kind != current_kind` is false when neither side is given, and a PERMIT beside it wins. A variable that was read and is null is given (it is in the map) and is unchanged.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

func guarded(t *testing.T) policy.Set {
	t.Helper()
	sc := predicate.Scope{
		Entities:  map[string]map[string]predicate.Type{"record": {"owner": predicate.Reference}},
		Variables: map[string]predicate.Type{"new_kind": predicate.String, "current_kind": predicate.String, "subject_resource": predicate.Reference},
	}
	v := must(policy.Parse(doc("p", "1",
		rule("p.permit", "DEFAULT", "PERMIT", "a", "true", "p.reason.ok", "AT_DECISION"),
		rule("p.deny_change", "PROHIBITION", "REJECT", "a", "new_kind != current_kind", "p.reason.change", "AT_DECISION"),
		rule("p.owned", "PROHIBITION", "REJECT", "b", "exists(record where record.owner == subject_resource)", "p.reason.owned", "AT_DECISION"),
		rule("p.permit_b", "DEFAULT", "PERMIT", "b", "true", "p.reason.ok", "AT_DECISION"),
	), policy.Vocabulary{Scope: sc, Targets: []string{"a", "b"}}))
	return must(policy.NewSet(must(v.WithMeta(policy.Meta{Status: policy.Active, EffectiveFrom: 1, PublishedAt: 1}))))
}

func TestAnUnboundVariableMakesTheEngineRefuse(t *testing.T) {
	s := guarded(t)
	str := predicate.Str
	for name, c := range map[string]struct {
		target string
		vars   map[string]predicate.Value
	}{
		"neither side given":               {"a", map[string]predicate.Value{}},
		"no map at all":                    {"a", nil},
		"only the new one given":           {"a", map[string]predicate.Value{"new_kind": str("x")}},
		"only the current one given":       {"a", map[string]predicate.Value{"current_kind": str("x")}},
		"named only inside a where clause": {"b", map[string]predicate.Value{}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.Evaluate("p", policy.Request{Target: c.target, Now: 10, AdmittedAt: 10, Env: predicate.Env{Variables: c.vars}})
			if !errors.Is(err, policy.ErrCondition) {
				t.Fatalf("err = %v, effect %q; want ErrCondition and no result", err, got.Effect)
			}
			if got.Effect != "" || got.Winner != nil || len(got.Applied) != 0 {
				t.Fatalf("a refusal carries no result, got %+v", got)
			}
		})
	}
}

func TestBoundVariablesEvaluateAsBeforeAndOnlyTheTargetsRulesAreAsked(t *testing.T) {
	s := guarded(t)
	same := map[string]predicate.Value{"new_kind": predicate.Str("x"), "current_kind": predicate.Str("x")}
	if got := eval(t, s, "a", 10, same); got.Effect != policy.Permit {
		t.Fatalf("the same kind is permitted, got %s (%s)", got.Effect, got.Reason)
	}
	changed := map[string]predicate.Value{"new_kind": predicate.Str("y"), "current_kind": predicate.Str("x")}
	if got := eval(t, s, "a", 10, changed); got.Effect != policy.Reject {
		t.Fatalf("a changed kind is refused, got %s", got.Effect)
	}
	// target b reads subject_resource only: new_kind and current_kind belong to target a's rules and are not asked of it
	if got := eval(t, s, "b", 10, map[string]predicate.Value{"subject_resource": predicate.Ref("r:1")}); got.Effect != policy.Permit {
		t.Fatalf("target b needs only its own variable, got %s", got.Effect)
	}
}
