package session_test

// BEN-39 P7b (A1497 item 1 as A1510 narrows it; ruling A1; INV-12, AGENT-10): the agent route audits its body-identity refusal by the same member names the edge's
// body guard refuses, read the same way (Unicode simple case folding, at any depth), so the two cannot drift apart. SYNTHETIC values.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

func TestNamesIdentityIsTheBodyGuardsReading(t *testing.T) {
	for body, want := range map[string]bool{
		`{"principal_id":"usr_SYNTH09"}`:                true,
		`{"a":{"tenant_id":"ten_SYNTH02"}}`:             true,
		`{"a":[{"b":{"Roles":["x"]}}]}`:                 true,
		`{"ſub":"usr_SYNTH09"}`:                         true, // U+017F folds to "s", as encoding/json matches it
		`{"capability_id":"work.cap.move_item"}`:        false,
		`{"a":["principal_id"]}`:                        false, // a value, not a member name
		`{"principal_id":`:                              false, // not one JSON document
		`{"a":1}{"principal_id":"usr_SYNTH09"}`:         false, // two documents: the request is refused as malformed, not read
		`{"principal_id":"usr_SYNTH09"}{}`:              false, // the same, whatever the first document names
		``:                                              false,
		`"principal_id"`:                                false,
		`{"queue":"REVIEW","token_count":1,"login1":2}`: false,
	} {
		if got := session.NamesIdentity([]byte(body)); got != want {
			t.Errorf("%s: %v; want %v", body, got, want)
		}
	}
}
