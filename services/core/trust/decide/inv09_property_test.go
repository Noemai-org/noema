package decide_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-09 as a property. For any basis, an ALLOW or a CONFIRM is accepted exactly when it names the pack version, the time, every policy rule
// with its version, the evidence snapshot and the freshness of its evidence; an accepted decision gives back exactly the versions it was given. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestINV09AnAllowOrConfirmIsAcceptedExactlyWhenItRecordsEveryVersionItRestedOn(t *testing.T) {
	r := resolvedIntent(t)
	rapid.Check(t, func(rt *rapid.T) {
		b := fullBasis()
		if rapid.Bool().Draw(rt, "no pack version") {
			b.PackVersion = ""
		}
		if rapid.Bool().Draw(rt, "no policy rules") {
			b.PolicyRules = nil
		}
		if rapid.Bool().Draw(rt, "no snapshot") {
			b.EvidenceSnapshotID = ""
		}
		if rapid.Bool().Draw(rt, "no freshness") {
			b.EvidenceFreshness = nil
		}
		if rapid.Bool().Draw(rt, "no time") {
			b.EvaluatedAt = 0
		}
		if rapid.Bool().Draw(rt, "a rule without a version") {
			b.PolicyRules = []decide.PolicyRuleVersion{{RuleID: "r", PolicyID: "p"}}
		}
		whole := b.PackVersion != "" && b.EvaluatedAt > 0 && len(b.PolicyRules) > 0 && b.PolicyRules[0].Version != "" && b.EvidenceSnapshotID != "" && len(b.EvidenceFreshness) > 0
		for name, build := range map[string]func() (decide.Decision, error){
			"ALLOW":   func() (decide.Decision, error) { return r.Allow(allPass) },
			"CONFIRM": func() (decide.Decision, error) { return r.Confirm(allPass) },
		} {
			d, err := build()
			if err != nil {
				rt.Fatal(err)
			}
			got, err := d.WithBasis(b)
			if whole != (err == nil) {
				rt.Fatalf("%s: basis %+v accepted=%v, want %v", name, b, err == nil, whole)
			}
			if err == nil {
				gb := got.Basis()
				if gb.PackVersion != b.PackVersion || gb.EvidenceSnapshotID != b.EvidenceSnapshotID || len(gb.PolicyRules) != len(b.PolicyRules) || gb.PolicyRules[0] != b.PolicyRules[0] || !got.HasCompleteBasis() {
					rt.Fatalf("%s: the decision does not give back the versions it was given", name)
				}
			}
		}
	})
}
