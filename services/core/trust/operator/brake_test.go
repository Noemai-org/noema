package operator_test

// EXE-12 (REQ-EXE-008, REQ-SEC-001; INV-12; A1959, A2165; SYNTHETIC): a token that clears a scope of the brake names that scope and that tenant, and is for nothing else.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/operator"
)

func TestATokenClearsTheOneScopeItNames(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	c := goodClaims(t)
	tenant := c["tenant_id"].(string)
	c["permissions"] = []string{"brake.clear"}
	c["action_hash"] = handHash(`{"action":"brake.clear","scope_key":"usr_p1","scope_kind":"PRINCIPAL","tenant_id":"` + tenant + `"}`)
	tok := mint(t, key, goodHeader(), c)
	got, err := v.VerifyBrakeClear(tok, tenant, "PRINCIPAL", "usr_p1")
	if err != nil || got.Operator.TenantID != tenant || got.Operator.TokenID == "" || len(got.Operator.Permissions) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, ask := range map[string][3]string{"another scope": {tenant, "PRINCIPAL", "usr_p2"}, "another kind": {tenant, "CAPABILITY", "usr_p1"}, "another tenant": {"ten_other", "PRINCIPAL", "usr_p1"}} {
		if _, err := v.VerifyBrakeClear(tok, ask[0], ask[1], ask[2]); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v, want ErrNotForThisRequest", name, err)
		}
	}
	if _, err := v.VerifyOpen(tok, tenant, openRef); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a handoff opened with a token to clear a scope: %v", err)
	}
	if _, err := v.VerifyBrakeClear(mint(t, key, goodHeader(), openClaims(t)), tenant, "PRINCIPAL", "usr_p1"); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a scope cleared with a token to open a handoff: %v", err)
	}
	c["aud"] = "approver"
	if _, err := v.VerifyBrakeClear(mint(t, key, goodHeader(), c), tenant, "PRINCIPAL", "usr_p1"); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("another kind of token: %v", err)
	}
}
