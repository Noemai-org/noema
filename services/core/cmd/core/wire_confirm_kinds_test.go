package main

// BEN-39 P6b item 10 (A1678, A1490 D6; CON-09; SYNTHETIC): the requester's actor kind the confirmation route resolves with is read from the stored intent: an intent-object.v5
// document is an agent's proposal and must say AGENT; an intent-object.v3 document is a person's intent and has no kind (never read as HUMAN). Anything else is refused, never a
// person's request.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func TestTheRequesterKindIsTheStoredIntents(t *testing.T) {
	for name, c := range map[string]struct {
		doc, want string
	}{
		"a person's intent":   {`{"schema_version":"3.0","principal":{"principal_id":"usr_SYNTH01"}}`, ""},
		"an agent's proposal": {`{"schema_version":"5.0","principal":{"principal_id":"usr_SYNTH01","actor_kind":"AGENT","delegation_ref":"dlg_SYNTH01"}}`, confirm.ActorKindAgent},
	} {
		if got, err := actorKindOf([]byte(c.doc)); err != nil || got != c.want {
			t.Errorf("%s: %q %v; want %q", name, got, err, c.want)
		}
	}
	for name, doc := range map[string]string{
		"a v5 document with no kind":    `{"schema_version":"5.0","principal":{"principal_id":"usr_SYNTH01"}}`,
		"a v5 document of another kind": `{"schema_version":"5.0","principal":{"principal_id":"usr_SYNTH01","actor_kind":"HUMAN"}}`,
		"another version":               `{"schema_version":"4.0","principal":{"principal_id":"usr_SYNTH01"}}`,
		"no version":                    `{"principal":{"principal_id":"usr_SYNTH01"}}`,
		"not JSON":                      `{`,
	} {
		if got, err := actorKindOf([]byte(doc)); err == nil {
			t.Errorf("%s: read as %q", name, got)
		}
	}
}
