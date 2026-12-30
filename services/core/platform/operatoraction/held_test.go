package operatoraction_test

// UI-08, the console's step-up for ONE exact decision on a held action (REQ-TRU-017, REQ-SEC-001; INV-03, INV-12, INV-17; AGENT-08; A2305, A2381; O9 of docs#485). A decision on a hold is a kind of action
// of this form: the sign-in the person makes is bound to the hold, the version they were shown, the decision and a hash of their own words, so a token for one decision is never a token for another. Its hash
// is the very hash trust/operator.HeldActionHash recomputes. SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var heldVersion = "h" + strings.Repeat("a", 64)

func reasonHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestAHeldDecisionHasTheHashTrustRecomputesForEveryDecision(t *testing.T) { // INV-03: the token the console asks for is the one the ops process's verifier accepts
	for _, c := range []struct {
		kind              operatoraction.Kind
		decision, observe string
	}{
		{operatoraction.HeldOverride, "OVERRIDE", ""},
		{operatoraction.HeldDecide, "REFUSE", ""},
		{operatoraction.HeldDecide, "RECHECK", ""},
		{operatoraction.HeldDecide, "RECORD_OUTCOME", "HAPPENED"},
		{operatoraction.HeldDecide, "RECORD_OUTCOME", "DID_NOT_HAPPEN"},
	} {
		words := "checked with the branch"
		if c.decision == "RECHECK" {
			words = ""
		}
		want, err := operator.HeldActionHash(tenant, operator.HeldAction{Ref: "inv_01A", Version: heldVersion, Decision: c.decision, ReasonHash: reasonHash(words), Observed: c.observe})
		if err != nil {
			t.Fatal(err)
		}
		a, err := operatoraction.New(c.kind, tenant, newID(t), operatoraction.HeldDecisionParams("inv_01A", heldVersion, c.decision, reasonHash(words), c.observe))
		if err != nil {
			t.Fatalf("%s: %v", c.decision, err)
		}
		if a.Hash() != want {
			t.Errorf("%s %s: hash %s, trust computes %s", c.kind, c.decision, a.Hash(), want)
		}
		perm, _ := operator.HeldPermission(c.decision)
		if a.Permission() != perm {
			t.Errorf("%s: permission %q, trust says %q", c.decision, a.Permission(), perm)
		}
	}
}

func TestEveryPartOfADecisionChangesTheHashAndTheConsolesHandleDoesNot(t *testing.T) { // INV-03, INV-12: exact-bound
	mk := func(tn, ref, ver, dec, words, obs string, id string) string {
		k := operatoraction.HeldDecide
		if dec == "OVERRIDE" {
			k = operatoraction.HeldOverride
		}
		a, err := operatoraction.New(k, tn, id, operatoraction.HeldDecisionParams(ref, ver, dec, reasonHash(words), obs))
		if err != nil {
			t.Fatal(err)
		}
		return a.Hash()
	}
	id := "ota_AAAAAAAAAAAAAAAAAAAAAA"
	base := mk(tenant, "inv_01A", heldVersion, "REFUSE", "words", "", id)
	for name, other := range map[string]string{
		"tenant":    mk("ten_OTHER", "inv_01A", heldVersion, "REFUSE", "words", "", id),
		"action":    mk(tenant, "inv_01B", heldVersion, "REFUSE", "words", "", id),
		"version":   mk(tenant, "inv_01A", "h"+strings.Repeat("b", 64), "REFUSE", "words", "", id),
		"decision":  mk(tenant, "inv_01A", heldVersion, "OVERRIDE", "words", "", id),
		"the words": mk(tenant, "inv_01A", heldVersion, "REFUSE", "other words", "", id),
		"recorded":  mk(tenant, "inv_01A", heldVersion, "RECORD_OUTCOME", "words", "HAPPENED", id),
	} {
		if other == base {
			t.Errorf("a change of the %s kept the hash", name)
		}
	}
	if mk(tenant, "inv_01A", heldVersion, "REFUSE", "words", "", "ota_BBBBBBBBBBBBBBBBBBBBBB") != base {
		t.Error("the console's handle on the action changed the hash the token is bound to")
	}
	if mk(tenant, "inv_01A", heldVersion, "RECORD_OUTCOME", "w", "HAPPENED", id) == mk(tenant, "inv_01A", heldVersion, "RECORD_OUTCOME", "w", "DID_NOT_HAPPEN", id) {
		t.Error("what the operator says they saw is not in the hash")
	}
}

func TestADecisionThatIsNotExactlyOneIsRefused(t *testing.T) { // no value is guessed
	id := newID(t)
	h := reasonHash("w")
	okP := func() map[string]any {
		return operatoraction.HeldDecisionParams("inv_01A", heldVersion, "REFUSE", h, "")
	}
	with := func(f func(map[string]any)) map[string]any { p := okP(); f(p); return p }
	cases := map[string]struct {
		kind operatoraction.Kind
		p    map[string]any
	}{
		"override on the decide kind":    {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "OVERRIDE", h, "")},
		"refuse on the override kind":    {operatoraction.HeldOverride, okP()},
		"an unknown decision":            {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "APPROVE", h, "")},
		"a ref that is not an action":    {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("hof_01A", heldVersion, "REFUSE", h, "")},
		"a version that is not a hold's": {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", "v1", "REFUSE", h, "")},
		"a hash that is not a hash":      {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "REFUSE", "sha256:zz", "")},
		"an attestation on a refusal":    {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "REFUSE", h, "HAPPENED")},
		"a recorded outcome with none":   {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "RECORD_OUTCOME", h, "")},
		"an attestation that is no word": {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A", heldVersion, "RECORD_OUTCOME", h, "MAYBE")},
		"another member":                 {operatoraction.HeldDecide, with(func(p map[string]any) { p["operator"] = "usr_x" })},
		"a missing member":               {operatoraction.HeldDecide, with(func(p map[string]any) { delete(p, "reason_hash") })},
		"a version that is not a string": {operatoraction.HeldDecide, with(func(p map[string]any) { p["hold_version"] = int64(1) })},
		"a path in the ref":              {operatoraction.HeldDecide, operatoraction.HeldDecisionParams("inv_01A/../x", heldVersion, "REFUSE", h, "")},
	}
	for name, c := range cases {
		if _, err := operatoraction.New(c.kind, tenant, id, c.p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
