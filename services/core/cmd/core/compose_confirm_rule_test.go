package main

// A1565 (BEN-AUTH-0953; REQ-TRU-004, REQ-TRU-015; INV-01, INV-16, INV-17, INV-19): a real pack's CONFIRM rule over one sealed scalar field is decided by the real policy engine. The field says YES: the effect is CONFIRM,
// whatever a permit rule of the same capability says; it says NO: PERMIT; the row gives none: never PERMIT (fail closed); a substitution is still REJECT. Nothing names an industry or a pack: the rule, the variable, the
// value and the capability come from the pack (INV-14). Everything is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// confirmFacts gives each variable of the capability's rules the value the case says, by name; a variable it does not hold is a test failure, and an entity is never given.
type confirmFacts struct {
	values map[string]predicate.Value
	t      *testing.T
}

func (f confirmFacts) PolicyFacts(_ context.Context, _ intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	if len(need.Entities) != 0 {
		f.t.Errorf("the rules read the entities %v: they must read the scalar and no list", need.Entities)
	}
	out := intakeadapters.FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for _, name := range need.Variables {
		v, ok := f.values[name]
		if !ok {
			continue // a variable the case does not give is a field the row does not give
		}
		out.Variables[name] = v
	}
	return out, nil
}

func TestAConfirmRuleOverAScalarAsksForAnApprovalAtItsValueAndOnlyPermitsAtTheOther(t *testing.T) {
	_, reg, _ := packInputsFixture(t)
	var proved int
	for _, rp := range realPacks {
		parts, _ := reg.PartsOfSetRef("ten_aa", rp.ref)
		var doc struct {
			Policy json.RawMessage `json:"policy"`
			Nodes  []struct {
				ID string `json:"node_id"`
			} `json:"intent_nodes"`
		}
		if err := json.Unmarshal(parts.Pack, &doc); err != nil {
			t.Fatal(err)
		}
		var rules struct {
			Version string `json:"version"`
			Rules   []struct {
				Effect    string   `json:"effect"`
				AppliesTo []string `json:"applies_to"`
				Condition string   `json:"condition"`
			} `json:"rules"`
		}
		if err := json.Unmarshal(doc.Policy, &rules); err != nil {
			t.Fatal(err)
		}
		for _, r := range rules.Rules {
			variable, want, ok := strings.Cut(r.Condition, " == '")
			if r.Effect != "CONFIRM" || !ok || !strings.Contains(variable, ".") || strings.ContainsAny(variable, " ()") {
				continue
			}
			want = strings.TrimSuffix(want, "'")
			hash, err := policy.DocumentHash(doc.Policy)
			if err != nil {
				t.Fatal(err)
			}
			book, err := intakeadapters.LoadPolicyBook(parts.Pack)
			if err != nil {
				t.Fatal(err)
			}
			base := map[string]predicate.Value{"subject_resource": predicate.Ref("res_1"), "new_channel_kind": predicate.Enum("EMAIL"), "profile.current_channel_kind": predicate.Enum("EMAIL")}
			for name, tc := range map[string]struct {
				have predicate.Value
				want string
			}{
				"the field says the value":       {predicate.Enum(want), "CONFIRM"},
				"the field says the other value": {predicate.Enum("NO"), "PERMIT"},
				"the row gives no value for it":  {predicate.Value{}, ""},
			} {
				values := map[string]predicate.Value{}
				for k, v := range base {
					values[k] = v
				}
				if tc.have != (predicate.Value{}) {
					values[variable] = tc.have
				}
				p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: versionedPub{rules.Version, hash}, Admissions: admFake{}, Facts: confirmFacts{values: values, t: t}})
				if err != nil {
					t.Fatal(err)
				}
				got, err := p.Evaluate(context.Background(), intake.PolicyQuery{TenantID: "ten_aa", IntentID: "int_1", IntentVersion: 1, Now: 10, CapabilityID: r.AppliesTo[0], IntentNode: doc.Nodes[0].ID, SnapshotID: "evs_s1"})
				switch {
				case tc.want == "" && err == nil && string(got.Effect) == "PERMIT":
					t.Errorf("%s: %s: a row with no value was permitted", rp.ref, name)
				case tc.want != "" && err != nil:
					t.Errorf("%s: %s: %v", rp.ref, name, err)
				case tc.want != "" && string(got.Effect) != tc.want:
					t.Errorf("%s: %s: effect %s (%s), want %s", rp.ref, name, got.Effect, got.ReasonCode, tc.want)
				}
			}
			proved++
		}
	}
	if proved == 0 {
		t.Fatal("no real pack carries a CONFIRM rule over one sealed scalar; A1565's rule is missing")
	}
}
