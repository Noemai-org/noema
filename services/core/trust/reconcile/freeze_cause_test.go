package reconcile_test

// A794, A799, A800 (interim, relayed; REQ-RES-002; INV-12, INV-20): a freeze row has a cause. A compensation freeze is built from a confirmed compensation and is lifted only by an operator-resolved
// decision, which `admin` writes through EL's route (A802); Trust builds no such lift. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestAnEmptyCauseReadsAsContradictionAndOnlyTheTwoCausesAreValid(t *testing.T) {
	if got := reconcile.FreezeCause("").OrDefault(); got != reconcile.CauseContradiction {
		t.Errorf("empty cause reads as %q; want CONTRADICTION (every row written before the member existed)", got)
	}
	for c, want := range map[reconcile.FreezeCause]bool{reconcile.CauseContradiction: true, reconcile.CauseCompensation: true, "": false, "reversal": false, "OTHER": false} {
		if c.Valid() != want {
			t.Errorf("Valid(%q) = %v; want %v", c, c.Valid(), want)
		}
	}
}

func TestACompensationFreezeIsBuiltFromAConfirmedCompensationWithItsFacts(t *testing.T) {
	s, err := reconcile.NewCompensationFreeze("ten_aa", "sim.transaction:TX1", "sim.recon.rules@2", "R9@2", []string{"ev_B", "ev_A", "ev_A"})
	if err != nil || s.Cause != reconcile.CauseCompensation || s.Target != "sim.transaction:TX1" || s.RulesetID != "sim.recon.rules@2" || s.RuleID != "R9@2" {
		t.Fatalf("freeze %+v, err %v; want a REVERSAL row with its facts", s, err)
	}
	if len(s.Evidence) != 2 || s.Evidence[0] != "ev_A" || s.Evidence[1] != "ev_B" {
		t.Errorf("evidence %v; want it sorted and without duplicates", s.Evidence)
	}
	for name, args := range map[string][4]string{"no tenant": {"", "x:1", "r@1", "R@1"}, "no target": {"ten_aa", "", "r@1", "R@1"}, "no rule set": {"ten_aa", "x:1", "", "R@1"}} {
		if _, err := reconcile.NewCompensationFreeze(args[0], args[1], args[2], args[3], nil); !errors.Is(err, reconcile.ErrFreezeFacts) {
			t.Errorf("%s: error %v; want ErrFreezeFacts", name, err)
		}
	}
}

func TestTheTrustClearingConstructorStillRefusesAnOperator(t *testing.T) {
	if _, err := reconcile.NewFreezeCleared("ten_aa", "x:1", reconcile.ClearedBy("OPERATOR"), "dec_01J9X3"); !errors.Is(err, reconcile.ErrNotCleared) {
		t.Errorf("error %v; want ErrNotCleared (Trust builds no operator lift; `admin` writes that clearing, A802)", err)
	}
}
