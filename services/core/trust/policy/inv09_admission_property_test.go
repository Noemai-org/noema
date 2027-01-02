package policy_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326; SR2 on noema#1917): INV-09, the AT_ADMISSION half, as a property. A rule that is evaluated AT_ADMISSION comes from the policy version
// in force at admitted_at, whatever the clock says now; both versions a decision used are recorded. SYNTHETIC. The basis half (every version a decision rested on is
// named) is the property in trust/decide.

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/policy"
)

func TestINV09AnAdmissionRuleComesFromTheVersionInForceAtAdmissionWhateverTheClockSaysNow(t *testing.T) {
	s := must(policy.NewSet(
		retired("p", "1", 100,
			rule("adm_old", "WORKFLOW", "REJECT", "a", "true", "R_ADM_OLD", "AT_ADMISSION"),
			rule("dec_old", "DEFAULT", "PERMIT", "a", "true", "R_DEC_OLD", "AT_DECISION")),
		active("p", "2", 300,
			rule("adm_new", "WORKFLOW", "ESCALATE", "a", "true", "R_ADM_NEW", "AT_ADMISSION"),
			rule("dec_new", "DEFAULT", "PERMIT", "a", "true", "R_DEC_NEW", "AT_DECISION"))))
	rapid.Check(t, func(rt *rapid.T) {
		admitted := int64(rapid.IntRange(0, 500).Draw(rt, "admitted at"))
		now := admitted + int64(rapid.IntRange(0, 500).Draw(rt, "seconds from admission to the decision"))
		if now < 300 { // a decision is taken under the version in force now: v2 is not in force before 300, so v1 decides
			now = 300
		}
		got, err := s.Evaluate("p", policy.Request{Target: "a", Now: now, AdmittedAt: admitted})
		if err != nil {
			rt.Fatal(err)
		}
		used := map[string]string{}
		for _, a := range got.Applied {
			used[a.RuleID] = a.Version
		}
		switch {
		case admitted < 100: // no version existed at admission: no admission rule applies
			if _, any := used["adm_old"]; any {
				rt.Fatalf("admitted at %d, before any version: adm_old applied: %v", admitted, used)
			}
			if _, any := used["adm_new"]; any {
				rt.Fatalf("admitted at %d, before any version: adm_new applied: %v", admitted, used)
			}
		case admitted < 300:
			if !reflect.DeepEqual(used, map[string]string{"adm_old": "1", "dec_new": "2"}) {
				rt.Fatalf("admitted at %d (v1 in force), decided at %d (v2): rule to version %v", admitted, now, used)
			}
			if !reflect.DeepEqual(got.Versions, []policy.VersionRef{{PolicyID: "p", Version: "1"}, {PolicyID: "p", Version: "2"}}) {
				rt.Fatalf("admitted at %d: versions recorded %+v", admitted, got.Versions)
			}
		default:
			if !reflect.DeepEqual(used, map[string]string{"adm_new": "2", "dec_new": "2"}) {
				rt.Fatalf("admitted at %d (v2 in force): rule to version %v", admitted, used)
			}
			if !reflect.DeepEqual(got.Versions, []policy.VersionRef{{PolicyID: "p", Version: "2"}}) {
				rt.Fatalf("admitted at %d: one version used, got %+v", admitted, got.Versions)
			}
		}
	})
}
