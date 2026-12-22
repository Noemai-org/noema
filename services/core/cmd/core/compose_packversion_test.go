package main

// UND-GW1, A1425, acct half (REQ-RES-001; INV-19, INV-21): the second pack's evidence mapping declares which members of its profile source's stored payload hold the version token and the
// marker that says the read answered. The mapping reads a token only from a payload marked complete (the boolean true), and a payload with no usable token gives none: nothing is guessed.
// The token is opaque text here (A1425). SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

const secondPackProfileSource = "acct.src.profile_system"

func TestTheSecondPacksProfileSourceGivesItsVersionTokenOnlyFromACompleteRead(t *testing.T) {
	p, err := loadPackParts(realSet(t), "acct@1", testPackLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Mapping.DeclaresTargetVersion(secondPackProfileSource) {
		t.Fatal("the mapping does not declare a version token for the profile source")
	}
	cases := []struct {
		name    string
		payload map[string]any
		want    string
		wantErr error
	}{
		{"complete with a token", map[string]any{"version_token": "v7", "complete": true}, "v7", nil},
		{"the token is opaque text", map[string]any{"version_token": "0:a/b c", "complete": true}, "0:a/b c", nil},
		{"not marked complete", map[string]any{"version_token": "v7", "complete": false}, "", mapping.ErrIncomplete},
		{"no marker", map[string]any{"version_token": "v7"}, "", mapping.ErrIncomplete},
		{"the marker is text, not the boolean", map[string]any{"version_token": "v7", "complete": "true"}, "", mapping.ErrIncomplete},
		{"complete with no token", map[string]any{"complete": true}, "", mapping.ErrBadToken},
		{"complete with an empty token", map[string]any{"version_token": "", "complete": true}, "", mapping.ErrBadToken},
		{"complete with a token that is not text", map[string]any{"version_token": 7, "complete": true}, "", mapping.ErrBadToken},
	}
	for _, c := range cases {
		got, err := p.Mapping.TargetVersion(secondPackProfileSource, c.payload)
		if !errors.Is(err, c.wantErr) || got != c.want {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.name, got, err, c.want, c.wantErr)
		}
	}
}
