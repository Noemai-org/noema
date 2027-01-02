package modes_test

// TRU-RELEASE-2b (A2026; REQ-TRU-017; SoT v1.18 §39 "SHADOW"): a refusal of a step says which mode was in force, so the Writer can tell a SHADOW capability, whose decision is recorded and
// issues no grant, from an OFF or READ one and from one with no setting, which are refused and recorded as nothing. SYNTHETIC values.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// A2026: only a capability in SHADOW (after the caps) is a shadow refusal.
func TestOnlyAShadowCapabilityIsAShadowRefusal(t *testing.T) {
	for name, c := range map[string]*modes.Config{"shadow": conf(1, true, modes.WriteShadow), "off": conf(1, true, modes.WriteOff), "read": conf(1, false, modes.WriteOff)} {
		_, err := modes.AuthorizeStep(c, open, named, t0)
		refused(t, err, modes.CodeModeInsufficient)
		if got, want := modes.IsShadow(err), name == "shadow"; got != want {
			t.Errorf("%s: IsShadow = %v, want %v", name, got, want)
		}
	}
}

// A2026: a cap below the setting makes the capability SHADOW (a connector with no current qualification caps at SHADOW), and that is a shadow refusal; a setting above SHADOW with every cap open is not.
func TestACapThatLowersTheCapabilityToShadowIsAShadowRefusal(t *testing.T) {
	_, err := modes.AuthorizeStep(conf(1, true, modes.WriteGoverned), modes.Caps{Pack: modes.Governed, Tier: modes.Shadow, Policy: modes.Governed}, named, t0)
	refused(t, err, modes.CodeModeInsufficient)
	if !modes.IsShadow(err) {
		t.Error("a GOVERNED setting capped to SHADOW is not a shadow refusal")
	}
}

// A2026: every other refusal is not shadow, whatever it wraps, and a nil or a foreign error is not one. A refusal that names SHADOW under another code is not one either (a lying gate cannot make a shadow).
func TestNothingElseIsAShadowRefusal(t *testing.T) {
	_, err := modes.AuthorizeStep(nil, open, named, t0)
	if modes.IsShadow(err) {
		t.Error("no setting is not shadow")
	}
	_, err = modes.AuthorizeStep(conf(3, true, modes.WriteAssisted), open, autonomous, t0)
	if modes.IsShadow(err) {
		t.Error("APPROVAL_REQUIRED is not shadow")
	}
	for name, e := range map[string]error{"nil": nil, "foreign": errors.New("synthetic"), "other code": &modes.Refusal{Code: modes.CodeNoConfig, InForce: modes.Shadow}} {
		if modes.IsShadow(e) {
			t.Errorf("%s is not a shadow refusal", name)
		}
	}
}
