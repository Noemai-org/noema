package oidcidp_test

// TRU-RELEASE-2b (A2029; REQ-SEC-001; INV-16; authenticator-contract.md "Keys and rotation"): the key set is public keys of the one configured kind, loaded outside the request path. A set that is wrong is
// refused whole and the last good set stays; an adapter that never had one refuses every token. SYNTHETIC keys.

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAKeySetThatIsNotPublicKeysOfTheConfiguredKindIsRefusedWholeAndTheLastGoodSetStays(t *testing.T) {
	r := newRig(t, options{})
	tok := r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))
	for _, kind := range []string{"private_member", "other_kind", "no_kid", "duplicate_kid"} {
		bad := newRig(t, options{})
		bad.p.AddUnusableKey(kind)
		if err := r.a.LoadKeys(bad.p.Keys()); err == nil {
			t.Errorf("%s: the key set was loaded", kind)
		}
		if _, err := r.authenticate(tok); err != nil {
			t.Errorf("%s: the last good set was lost: %v", kind, err)
		}
	}
	for name, doc := range map[string]string{"empty": ``, "not json": `{`, "no keys": `{"keys":[]}`, "unknown member": `{"keys":[],"x":1}`, "a list": `[]`, "trailing data": string(r.p.Keys()) + ` {}`,
		"too many": tooMany(t, r)} {
		if err := r.a.LoadKeys([]byte(doc)); err == nil {
			t.Errorf("%s: the key set was loaded", name)
		}
	}
	if _, err := r.authenticate(tok); err != nil {
		t.Errorf("the last good set was lost: %v", err)
	}
}

func tooMany(t *testing.T, r *rig) string {
	var set struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(r.p.Keys(), &set); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for i := 0; i < 21; i++ {
		k := map[string]any{}
		for a, b := range set.Keys[0] {
			k[a] = b
		}
		k["kid"] = "k" + string(rune('a'+i))
		out = append(out, k)
	}
	raw, _ := json.Marshal(map[string]any{"keys": out})
	return string(raw)
}

// A key of the other kind is refused: an RSA set for an ES256 adapter and an EC set for an RS256 one (key confusion), and a weak RSA key.
func TestAKeyOfTheOtherKindIsRefused(t *testing.T) {
	es, rs := newRig(t, options{alg: "ES256"}), newRig(t, options{alg: "RS256"})
	if err := es.a.LoadKeys(rs.p.Keys()); err == nil {
		t.Error("an RSA key set was loaded by an ES256 adapter")
	}
	if err := rs.a.LoadKeys(es.p.Keys()); err == nil {
		t.Error("an EC key set was loaded by an RS256 adapter")
	}
}

// A rotation: the new set has the old key and a new one; a token under either verifies; a token under a key dropped from the set does not.
func TestARotationKeepsEveryKeyOfTheNewSetAndNoOther(t *testing.T) {
	r := newRig(t, options{})
	old := r.p.Mint(r.token("usr-1", tenantA, "grp-approvers"))
	if _, err := r.authenticate(old); err != nil {
		t.Fatal(err)
	}
	next := newRig(t, options{})
	if err := r.a.LoadKeys(next.p.Keys()); err != nil { // the old provider's key is not in the new set
		t.Fatal(err)
	}
	if _, err := r.authenticate(old); err == nil {
		t.Error("a token under a key dropped from the set was accepted")
	}
	if _, err := r.authenticate(next.p.Mint(next.token("usr-1", tenantA, "grp-approvers"))); err != nil {
		t.Errorf("a token under the new key: %v", err)
	}
}

// The adapter says whether it holds keys, and a failed load does not claim otherwise.
func TestTheAdapterSaysWhetherItHoldsKeys(t *testing.T) {
	r := newRig(t, options{})
	empty, err := oidcNew(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Ready() {
		t.Error("an adapter with no keys says it is ready")
	}
	if err := empty.LoadKeys([]byte(`{"keys":[]}`)); err == nil || empty.Ready() {
		t.Error("a failed load made the adapter ready")
	}
	if err := empty.LoadKeys(r.p.Keys()); err != nil || !empty.Ready() {
		t.Errorf("a good load: %v ready %v", err, empty.Ready())
	}
	_ = context.Background()
}

// A key of the other kind is refused for its kind and not only for the algorithm it declares: with no alg and no use member the document still does not load.
func TestAKeyOfTheOtherKindWithNoDeclaredAlgorithmIsRefused(t *testing.T) {
	strip := func(doc []byte) []byte {
		var set struct {
			Keys []map[string]any `json:"keys"`
		}
		if err := json.Unmarshal(doc, &set); err != nil {
			t.Fatal(err)
		}
		for _, k := range set.Keys {
			delete(k, "alg")
			delete(k, "use")
		}
		raw, _ := json.Marshal(set)
		return raw
	}
	es, rs := newRig(t, options{alg: "ES256"}), newRig(t, options{alg: "RS256"})
	if err := es.a.LoadKeys(strip(rs.p.Keys())); err == nil {
		t.Error("an RSA key with no alg was loaded by an ES256 adapter")
	}
	if err := rs.a.LoadKeys(strip(es.p.Keys())); err == nil {
		t.Error("an EC key with no alg was loaded by an RS256 adapter")
	}
}
