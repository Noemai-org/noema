package operator_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-SEC-001; INV-12, INV-25; AGENT-15): the operator token that decides on one held action. It is bound to the tenant, the action, the version of the hold the person was
// shown, the decision, a hash of the person's own words and, for a recorded outcome, what they say they saw: so it decides nothing else, on no other version, in no other words, for no other tenant,
// and a token for a mode change, a release or a handoff decides nothing. An override needs its own permission. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var heldAction = operator.HeldAction{Ref: "inv_01SYNTHETIC", Version: "h" + strings.Repeat("abcdefgh", 8), Decision: "REFUSE", ReasonHash: "sha256:" + strings.Repeat("ab", 32)}

func heldClaims(t testing.TB, a operator.HeldAction) map[string]any {
	c := goodClaims(t)
	perm, _ := operator.HeldPermission(a.Decision)
	c["permissions"] = []string{perm}
	text := `{"action":"` + perm + `","action_ref":"` + a.Ref + `","decision":"` + a.Decision + `","hold_version":"` + a.Version + `",`
	if a.Observed != "" {
		text += `"observed":"` + a.Observed + `",`
	}
	text += `"reason_hash":"` + a.ReasonHash + `","tenant_id":"` + c["tenant_id"].(string) + `"}`
	c["action_hash"] = handHash(text)
	return c
}

func TestATokenDecidesTheOneHoldVersionDecisionAndWordsItNames(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	for _, a := range []operator.HeldAction{heldAction, func() operator.HeldAction { b := heldAction; b.Decision = "OVERRIDE"; return b }(),
		func() operator.HeldAction { b := heldAction; b.Decision, b.Observed = "RECORD_OUTCOME", "DID_NOT_HAPPEN"; return b }()} {
		c := heldClaims(t, a)
		tenant := c["tenant_id"].(string)
		got, err := v.VerifyHeld(mint(t, key, goodHeader(), c), tenant, a)
		if err != nil || got.Operator.TenantID != tenant || got.Operator.TokenID == "" {
			t.Fatalf("%s: %+v %v", a.Decision, got, err)
		}
		tenant2 := tenant
		for name, other := range map[string]operator.HeldAction{
			"another action":  func() operator.HeldAction { b := a; b.Ref = "inv_01OTHER"; return b }(),
			"another version": func() operator.HeldAction { b := a; b.Version = "h" + strings.Repeat("z", 64); return b }(),
			"other words":     func() operator.HeldAction { b := a; b.ReasonHash = "sha256:" + strings.Repeat("cd", 32); return b }(),
			"another decision": func() operator.HeldAction {
				b := a
				if a.Decision == "REFUSE" {
					b.Decision = "RECHECK"
				} else {
					b.Decision = "REFUSE"
				}
				return b
			}(),
			"another attestation": func() operator.HeldAction { b := a; b.Observed = "HAPPENED"; return b }(),
		} {
			if _, err := v.VerifyHeld(mint(t, key, goodHeader(), heldClaims(t, a)), tenant2, other); !errors.Is(err, operator.ErrNotForThisRequest) && !errors.Is(err, operator.ErrInvalid) {
				t.Errorf("%s of %s: %v, want a refusal", name, a.Decision, err)
			}
		}
		if _, err := v.VerifyHeld(mint(t, key, goodHeader(), heldClaims(t, a)), "ten_other", a); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("another tenant: %v", err)
		}
	}
}

func TestATokenForAnotherActionDecidesNothingOnAHoldAndTheReverse(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	tenant := goodClaims(t)["tenant_id"].(string)
	for name, c := range map[string]map[string]any{"a mode change": goodClaims(t), "an opening": openClaims(t)} {
		if _, err := v.VerifyHeld(mint(t, key, goodHeader(), c), tenant, heldAction); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := v.Verify(mint(t, key, goodHeader(), heldClaims(t, heldAction)), tenant, request()); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a decision token changed a mode: %v", err)
	}
	if _, err := v.VerifyOpen(mint(t, key, goodHeader(), heldClaims(t, heldAction)), tenant, "hof_01SYNTHETIC"); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a decision token opened a handoff: %v", err)
	}
	bad := heldClaims(t, heldAction)
	bad["aud"] = "approver"
	if _, err := v.VerifyHeld(mint(t, key, goodHeader(), bad), tenant, heldAction); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("another kind of token: %v", err)
	}
}

func TestAnOverrideHasItsOwnPermissionAndNoOtherDecisionDoes(t *testing.T) { // O9: "the override permission"; the other three decisions need `held.decide`
	for decision, want := range map[string]string{"OVERRIDE": "held.override", "REFUSE": "held.decide", "RECHECK": "held.decide", "RECORD_OUTCOME": "held.decide"} {
		if got, ok := operator.HeldPermission(decision); !ok || got != want {
			t.Errorf("%s needs %q, got %q %v", decision, want, got, ok)
		}
	}
	for _, bad := range []string{"", "override", "EXECUTE", "APPROVE", "REFUSE "} {
		if got, ok := operator.HeldPermission(bad); ok {
			t.Errorf("%q needs %q", bad, got)
		}
		a := heldAction
		a.Decision = bad
		if _, err := operator.HeldActionHash("ten_synth01", a); err == nil {
			t.Errorf("a hash of the decision %q", bad)
		}
	}
	if operator.PermissionHeldOverride != "held.override" || operator.PermissionHeldDecide != "held.decide" {
		t.Error("the permission names are the ones the console checks")
	}
}

func TestTheShapesOfTheActionAreHeld(t *testing.T) { // the hash is of members a person cannot widen
	for name, mutate := range map[string]func(*operator.HeldAction){
		"no ref": func(a *operator.HeldAction) { a.Ref = "" }, "a handoff ref": func(a *operator.HeldAction) { a.Ref = "hof_01SYNTHETIC" }, "a short version": func(a *operator.HeldAction) { a.Version = "habc" },
		"a bad hash": func(a *operator.HeldAction) { a.ReasonHash = "abc" }, "an attestation on a refusal": func(a *operator.HeldAction) { a.Observed = "HAPPENED" },
		"no attestation on an outcome": func(a *operator.HeldAction) { a.Decision, a.Observed = "RECORD_OUTCOME", "" }, "a verdict as an attestation": func(a *operator.HeldAction) { a.Decision, a.Observed = "RECORD_OUTCOME", "VERIFIED" },
	} {
		a := heldAction
		mutate(&a)
		if _, err := operator.HeldActionHash("ten_synth01", a); err == nil {
			t.Errorf("%s: a hash was made", name)
		}
	}
}
