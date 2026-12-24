package main

import "testing"

// N10 (PCK-07; INV-14): the drill's identifiers come from an embedded neutral fixture, and a fixture with a member missing or unknown stops the drill.
func TestTheDrillLoadsAWholeNeutralFixtureAndRefusesAPartialOne(t *testing.T) {
	f, err := loadFixture(fixtureJSON)
	if err != nil {
		t.Fatalf("the committed fixture does not load: %v", err)
	}
	if f.CapabilityID == "" || f.TargetRef == "" || f.Source == "" || f.PackVersion == "" || f.PolicyID == "" || f.PolicyRuleID == "" {
		t.Fatalf("the committed fixture has an empty member")
	}
	for _, bad := range []string{``, `{}`, `{"pack_version":"fixture.pack@1.0.0"}`, `{"unknown":"x"}`, `[]`} {
		if _, err := loadFixture([]byte(bad)); err == nil {
			t.Errorf("loaded %q", bad)
		}
	}
}
