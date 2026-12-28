package operator_test

// EXE-18 (REQ-TRU-010, REQ-SEC-004, REQ-SEC-001; INV-12; A1891, A2021): the operator token that opens one handoff. It is bound to that handoff in that tenant, so it opens no other and changes no mode, and a
// token for a mode change opens nothing. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const openRef = "hof_01SYNTHETIC"

func openClaims(t testing.TB) map[string]any {
	c := goodClaims(t)
	c["permissions"] = []string{operator.PermissionOpen}
	c["action_hash"] = handHash(`{"action":"handoff.open","handoff_ref":"hof_01SYNTHETIC","tenant_id":"` + c["tenant_id"].(string) + `"}`)
	return c
}

func TestATokenOpensTheOneHandoffItNames(t *testing.T) {
	key := newKey(t)
	v := verifier(t, key)
	c := openClaims(t)
	tenant := c["tenant_id"].(string)
	got, err := v.VerifyOpen(mint(t, key, goodHeader(), c), tenant, openRef)
	if err != nil || got.Operator.TenantID != tenant || got.Operator.TokenID == "" || len(got.Operator.Permissions) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, ask := range map[string][2]string{"another handoff": {tenant, "hof_01OTHER"}, "another tenant": {"ten_other", openRef}} {
		if _, err := v.VerifyOpen(mint(t, key, goodHeader(), openClaims(t)), ask[0], ask[1]); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v, want ErrNotForThisRequest", name, err)
		}
	}
	if _, err := v.Verify(mint(t, key, goodHeader(), openClaims(t)), tenant, request()); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a mode change with a token to open: %v", err)
	}
	if _, err := v.VerifyOpen(mint(t, key, goodHeader(), goodClaims(t)), tenant, openRef); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("an opening with a token for a mode change: %v", err)
	}
	bad := openClaims(t)
	bad["aud"] = "approver"
	if _, err := v.VerifyOpen(mint(t, key, goodHeader(), bad), tenant, openRef); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("another kind of token: %v", err)
	}
}
