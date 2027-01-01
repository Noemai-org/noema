package operator_test

// REC-07 (REQ-AUD-007, REQ-SEC-001; INV-12, INV-21; A2241, A2301 to A2306; SYNTHETIC): a token that corrects a wrong anchor names that tenant, that anchor (its key and its version ID) and that reason, and is
// for nothing else.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	wrongKeyOf = "anchors/ten_aa/00000000000000000001-snapshot.json"
	wrongVerOf = "3HL4kqtJlcpXroDTDmJ"
	reasonOf   = "the object stored under this key holds another tenant's head"
)

func correctClaims(t *testing.T, tenant string) map[string]any {
	t.Helper()
	h, err := operator.CorrectActionHash(tenant, wrongKeyOf, wrongVerOf, reasonOf)
	if err != nil {
		t.Fatal(err)
	}
	c := goodClaims(t)
	c["tenant_id"] = tenant
	c["permissions"] = []string{"anchor.correct"}
	c["action_hash"] = h
	return c
}

func TestATokenCorrectsTheOneAnchorItNamesForTheReasonItNames(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	tenant := goodClaims(t)["tenant_id"].(string)
	tok := mint(t, key, goodHeader(), correctClaims(t, tenant))
	got, err := v.VerifyCorrect(tok, tenant, wrongKeyOf, wrongVerOf, reasonOf)
	if err != nil || got.Operator.TenantID != tenant || got.Operator.TokenID == "" || len(got.Operator.Permissions) != 1 || got.Operator.Permissions[0] != operator.PermissionCorrect {
		t.Fatalf("%+v %v", got, err)
	}
	for name, ask := range map[string][4]string{
		"another key":             {tenant, wrongKeyOf + "x", wrongVerOf, reasonOf},
		"another version":         {tenant, wrongKeyOf, wrongVerOf + "x", reasonOf},
		"another reason":          {tenant, wrongKeyOf, wrongVerOf, reasonOf + " "},
		"another tenant":          {"ten_other", wrongKeyOf, wrongVerOf, reasonOf},
		"an empty reason":         {tenant, wrongKeyOf, wrongVerOf, ""},
		"key and version swapped": {tenant, wrongVerOf, wrongKeyOf, reasonOf},
	} {
		if _, err := v.VerifyCorrect(tok, ask[0], ask[1], ask[2], ask[3]); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v, want ErrNotForThisRequest", name, err)
		}
	}
	if _, err := v.VerifyBrakeClear(tok, tenant, "PRINCIPAL", "usr_p1"); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a scope cleared with a token to correct an anchor: %v", err)
	}
	if _, err := v.VerifyOpen(tok, tenant, openRef); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a handoff opened with a token to correct an anchor: %v", err)
	}
	if _, err := v.VerifyCorrect(mint(t, key, goodHeader(), openClaims(t)), tenant, wrongKeyOf, wrongVerOf, reasonOf); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("an anchor corrected with a token to open a handoff: %v", err)
	}
	c := correctClaims(t, tenant)
	c["aud"] = "approver"
	if _, err := v.VerifyCorrect(mint(t, key, goodHeader(), c), tenant, wrongKeyOf, wrongVerOf, reasonOf); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("another kind of token: %v", err)
	}
}

func TestTheHashOfACorrectionIsNotTheHashOfAnyOtherAction(t *testing.T) { // INV-12: the action word is in the hash
	a, err := operator.CorrectActionHash("ten_aa", wrongKeyOf, wrongVerOf, reasonOf)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := operator.BrakeClearActionHash("ten_aa", wrongKeyOf, wrongVerOf)
	o, _ := operator.OpenActionHash("ten_aa", wrongKeyOf)
	if a == b || a == o || a == "" {
		t.Fatalf("%s %s %s", a, b, o)
	}
}

func TestTheHashOfACorrectionIsTheSHA256OfTheRFC8785TextOfTheAction(t *testing.T) { // INV-12: the form is pinned by hand
	got, err := operator.CorrectActionHash("ten_aa", wrongKeyOf, wrongVerOf, reasonOf)
	if err != nil {
		t.Fatal(err)
	}
	want := handHash(`{"action":"anchor.correct","reason":"` + reasonOf + `","tenant_id":"ten_aa","wrong_key":"` + wrongKeyOf + `","wrong_version_id":"` + wrongVerOf + `"}`)
	if got != want {
		t.Fatalf("%s want %s", got, want)
	}
}
