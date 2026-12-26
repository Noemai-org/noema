package operator_test

import (
	"crypto/ecdsa"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// TRU-22 (A2236; REQ-TRU-017, INV-12): a login by a refused factor proves nobody, so its token is invalid for every action, whatever other factors it lists, and no policy may count on it.
func TestATokenOfARefusedFactorIsInvalidForEveryAction(t *testing.T) {
	key := newKey(t)
	v := verifierWith(t, key, func(c *operator.Config) { c.RefusedAMR = []string{"x_refused"} })
	for _, amr := range [][]string{{"x_refused"}, {"pwd", "hwk", "x_refused"}, {"x_refused", "hwk"}} {
		c := goodClaims(t)
		c["amr"] = amr
		if got, err := v.Verify(mint(t, key, goodHeader(), c), tenant, request()); !errors.Is(err, operator.ErrInvalid) || got.Operator.PrincipalID != "" {
			t.Errorf("%v: %+v %v", amr, got, err)
		}
	}
	if _, err := v.Verify(mint(t, key, goodHeader(), goodClaims(t)), tenant, request()); err != nil {
		t.Errorf("a login by other factors: %v", err)
	}
}

func TestAPolicyMayNotNameARefusedFactor(t *testing.T) {
	key := newKey(t)
	for _, refused := range [][]string{{"hwk"}, {"x_refused", "pwd"}, {""}} {
		c := operator.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Policy: policy, RefusedAMR: refused, Clock: clock.NewManual(epoch)}
		if _, err := operator.NewVerifier(c); err == nil {
			t.Errorf("%q: built", refused)
		}
	}
}
