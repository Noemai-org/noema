package trustpack_test

// BEN-39 P8 (A1557; OD-P-232 open; REQ-TRU-009, INV-16, AGENT-16; SYNTHETIC): the pack's STEP_UP requirement by actor kind, read from the verified bytes. A CONFIRM rule's params may carry
// required_assurance STEP_UP and an actor_kind (assurance-requirement.v1); any other use gives no answer at all, never a partial one. No real pack sets one (A1557: no default).

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

func withConfirmParams(t *testing.T, extra map[string]any, effect string) *trustpack.Pack {
	t.Helper()
	m := files(t)
	m[packFileName] = edit(t, m[packFileName], func(p map[string]any) {
		for _, r := range p["policy"].(map[string]any)["rules"].([]any) {
			rule := r.(map[string]any)
			if rule["effect"] != effect {
				continue
			}
			params, _ := rule["params"].(map[string]any)
			if params == nil {
				params = map[string]any{}
			}
			for k, v := range extra {
				params[k] = v
			}
			rule["params"] = params
			return
		}
		t.Fatalf("the real pack has no %s rule", effect)
	})
	return mustLoadFiles(t, m)
}

func TestTheRealPackRequiresNoStepUp(t *testing.T) {
	got, err := loadReal(t).StepUpActorKinds()
	if err != nil || len(got) != 0 {
		t.Fatalf("StepUpActorKinds = %v, %v; want none (A1557: no default)", got, err)
	}
}

func TestAStepUpRuleIsReadByCapabilityAndKind(t *testing.T) {
	want := map[string][]string{}
	for c := range accExpected(t, readPackFile(t, packFileName)) {
		want[c] = []string{"AGENT"}
	}
	p := withConfirmParams(t, map[string]any{"required_assurance": "STEP_UP", "actor_kind": "AGENT"}, "CONFIRM")
	got, err := p.StepUpActorKinds()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("StepUpActorKinds = %v, %v; want %v", got, err, want)
	}
	for c := range got {
		got[c][0] = "HUMAN"
	}
	again, err := p.StepUpActorKinds()
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("a caller's edit reached the pack: %v, %v", again, err)
	}
}

func TestAStepUpRuleThatCannotBeReadSoundlyGivesNoAnswer(t *testing.T) {
	cases := map[string]struct {
		effect string
		params map[string]any
	}{
		"on a PERMIT rule":      {"PERMIT", map[string]any{"required_assurance": "STEP_UP", "actor_kind": "AGENT"}},
		"no actor kind":         {"CONFIRM", map[string]any{"required_assurance": "STEP_UP"}},
		"an actor kind alone":   {"CONFIRM", map[string]any{"actor_kind": "AGENT"}},
		"an unknown actor kind": {"CONFIRM", map[string]any{"required_assurance": "STEP_UP", "actor_kind": "ROBOT"}},
		"SESSION":               {"CONFIRM", map[string]any{"required_assurance": "SESSION", "actor_kind": "AGENT"}},
		"a number":              {"CONFIRM", map[string]any{"required_assurance": 1, "actor_kind": "AGENT"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := withConfirmParams(t, tc.params, tc.effect).StepUpActorKinds()
			if !errors.Is(err, trustpack.ErrPack) || got != nil {
				t.Fatalf("got %v, %v; want ErrPack and no map", got, err)
			}
		})
	}
}

// A list is not a param value at all: the pack does not load (policy-rule.v2 params are scalars), so no accessor answers.
func TestAKindListIsRefusedAtLoad(t *testing.T) {
	m := files(t)
	m[packFileName] = edit(t, m[packFileName], func(p map[string]any) {
		for _, r := range p["policy"].(map[string]any)["rules"].([]any) {
			if rule := r.(map[string]any); rule["effect"] == "CONFIRM" {
				rule["params"].(map[string]any)["required_assurance"] = "STEP_UP"
				rule["params"].(map[string]any)["actor_kind"] = []any{"AGENT"}
				return
			}
		}
	})
	if p, err := loadFiles(t, m); err == nil || p != nil {
		t.Fatalf("a list of kinds loaded: %v", err)
	}
}
