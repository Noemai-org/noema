package decide_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-09 as a property. For any basis, an ALLOW or a CONFIRM is accepted exactly when it names the pack version, the time, every policy rule
// with its version, the evidence snapshot and the freshness of its evidence; an accepted decision gives back exactly the versions it was given. Data is SYNTHETIC.

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestINV09AnAllowOrConfirmIsAcceptedExactlyWhenItRecordsEveryVersionItRestedOn(t *testing.T) {
	checkINV09EachPartOnItsOwn(t) // the fixed examples first, every run
	r := resolvedIntent(t)
	rapid.Check(t, func(rt *rapid.T) {
		b := fullBasis()
		// Half the draws break exactly one part of the basis, so each part's refusal is reached on its own (a plain coin per part reaches "only the snapshot is missing" in one draw of 128:
		// the planted fault m09-snapshot stayed green in 7 of 40 runs at 100 checks before this). The other half break any parts together, as before.
		breaks := []func(*decide.Basis){
			func(b *decide.Basis) { b.PackVersion = "" },
			func(b *decide.Basis) { b.PolicyRules = nil },
			func(b *decide.Basis) { b.EvidenceSnapshotID = "" },
			func(b *decide.Basis) { b.EvidenceFreshness = nil },
			func(b *decide.Basis) { b.EvaluatedAt = 0 },
			func(b *decide.Basis) { b.PolicyRules = []decide.PolicyRuleVersion{{RuleID: "r", PolicyID: "p"}} },
		}
		if rapid.Bool().Draw(rt, "exactly one part is broken") {
			if i := rapid.IntRange(0, len(breaks)).Draw(rt, "which part (the last is none)"); i < len(breaks) {
				breaks[i](&b)
			}
		} else {
			for i, brk := range breaks {
				if rapid.Bool().Draw(rt, fmt.Sprintf("break part %d", i)) {
					brk(&b)
				}
			}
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

// The same refusal with no draw at all: each part of the basis missing on its own is refused for ALLOW and for CONFIRM, and the whole basis is accepted. These are the cases the planted
// faults of tools/ci/inv_mutants.py (m09-snapshot) change, so they are checked first and every run.
func TestINV09EachPartOfTheBasisMissingOnItsOwnIsRefused(t *testing.T) { checkINV09EachPartOnItsOwn(t) }

func checkINV09EachPartOnItsOwn(t *testing.T) {
	t.Helper()
	r := resolvedIntent(t)
	parts := map[string]func(*decide.Basis){
		"pack version": func(b *decide.Basis) { b.PackVersion = "" },
		"policy rules": func(b *decide.Basis) { b.PolicyRules = nil },
		"snapshot":     func(b *decide.Basis) { b.EvidenceSnapshotID = "" },
		"freshness":    func(b *decide.Basis) { b.EvidenceFreshness = nil },
		"evaluated at": func(b *decide.Basis) { b.EvaluatedAt = 0 },
		"rule version": func(b *decide.Basis) { b.PolicyRules = []decide.PolicyRuleVersion{{RuleID: "r", PolicyID: "p"}} },
	}
	for _, build := range []func(decide.ResolvedIntent) (decide.Decision, error){
		func(r decide.ResolvedIntent) (decide.Decision, error) { return r.Allow(allPass) },
		func(r decide.ResolvedIntent) (decide.Decision, error) { return r.Confirm(allPass) },
	} {
		d, err := build(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.WithBasis(fullBasis()); err != nil {
			t.Fatalf("INV-09: a whole basis is refused: %v", err)
		}
		for name, brk := range parts {
			b := fullBasis()
			brk(&b)
			if _, err := d.WithBasis(b); err == nil {
				t.Fatalf("INV-09: a basis with no %s is accepted", name)
			}
		}
	}
}
