package main

// N10 (PCK-07; INV-14): the drill needs identifiers shaped like a pack's, and the core names no pack. They come from a neutral, SYNTHETIC fixture built into the command; no pack of the tree uses them.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed neutral_fixture.json
var fixtureJSON []byte

type fixture struct {
	PackVersion  string `json:"pack_version"`
	PolicyID     string `json:"policy_id"`
	PolicyRuleID string `json:"policy_rule_id"`
	Source       string `json:"source"`
	CapabilityID string `json:"capability_id"`
	TargetRef    string `json:"target_ref"`
}

func loadFixture(raw []byte) (fixture, error) {
	var f fixture
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return fixture{}, fmt.Errorf("grantdrill: the fixture cannot be read: %w", err)
	}
	for _, v := range []string{f.PackVersion, f.PolicyID, f.PolicyRuleID, f.Source, f.CapabilityID, f.TargetRef} {
		if v == "" {
			return fixture{}, errors.New("grantdrill: the fixture has an empty member")
		}
	}
	return f, nil
}
