package reconcile_test

// A794, A799, A800 (interim, relayed; REQ-RES-002; INV-12, INV-20): a freeze row has a cause. A reversal freeze is built from a confirmed reversal and is lifted only by an operator-resolved
// decision that names the freeze row and the operator's name. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func TestAnEmptyCauseReadsAsContradictionAndOnlyTheTwoCausesAreValid(t *testing.T) {
	if got := reconcile.FreezeCause("").OrDefault(); got != reconcile.CauseContradiction {
		t.Errorf("empty cause reads as %q; want CONTRADICTION (every row written before the member existed)", got)
	}
	for c, want := range map[reconcile.FreezeCause]bool{reconcile.CauseContradiction: true, reconcile.CauseReversal: true, "": false, "reversal": false, "OTHER": false} {
		if c.Valid() != want {
			t.Errorf("Valid(%q) = %v; want %v", c, c.Valid(), want)
		}
	}
}

func TestAReversalFreezeIsBuiltFromAConfirmedReversalWithItsFacts(t *testing.T) {
	s, err := reconcile.NewReversalFreeze("ten_aa", "fin.transaction:TX1", "fin.recon.rules@2", "R9@2", []string{"ev_B", "ev_A", "ev_A"})
	if err != nil || s.Cause != reconcile.CauseReversal || s.Target != "fin.transaction:TX1" || s.RulesetID != "fin.recon.rules@2" || s.RuleID != "R9@2" {
		t.Fatalf("freeze %+v, err %v; want a REVERSAL row with its facts", s, err)
	}
	if len(s.Evidence) != 2 || s.Evidence[0] != "ev_A" || s.Evidence[1] != "ev_B" {
		t.Errorf("evidence %v; want it sorted and without duplicates", s.Evidence)
	}
	for name, args := range map[string][4]string{"no tenant": {"", "x:1", "r@1", "R@1"}, "no target": {"ten_aa", "", "r@1", "R@1"}, "no rule set": {"ten_aa", "x:1", "", "R@1"}} {
		if _, err := reconcile.NewReversalFreeze(args[0], args[1], args[2], args[3], nil); !errors.Is(err, reconcile.ErrFreezeFacts) {
			t.Errorf("%s: error %v; want ErrFreezeFacts", name, err)
		}
	}
}

func TestAnOperatorLiftNamesTheOperatorAndTheFreezeRow(t *testing.T) {
	l, err := reconcile.NewReversalCleared("ten_aa", "fin.transaction:TX1", "ops-alice.example", "evt_01J9X3")
	if err != nil || l.By != reconcile.ClearedByOperator || l.Operator != "ops-alice.example" || l.FreezeRow != "evt_01J9X3" || l.DecisionID != "" {
		t.Fatalf("lift %+v, err %v; want an OPERATOR lift naming the operator and the row, with no Trust decision id", l, err)
	}
	for name, args := range map[string][4]string{
		"no operator":            {"ten_aa", "x:1", "", "evt_1"},
		"an operator with space": {"ten_aa", "x:1", "ops alice", "evt_1"},
		"an operator with colon": {"ten_aa", "x:1", "ops:alice", "evt_1"},
		"a control character":    {"ten_aa", "x:1", "ops\nalice", "evt_1"},
		"no freeze row":          {"ten_aa", "x:1", "ops-alice", ""},
		"no tenant":              {"", "x:1", "ops-alice", "evt_1"},
		"no target":              {"ten_aa", "", "ops-alice", "evt_1"},
	} {
		if _, err := reconcile.NewReversalCleared(args[0], args[1], args[2], args[3]); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestTheTrustClearingConstructorStillRefusesAnOperator(t *testing.T) {
	if _, err := reconcile.NewFreezeCleared("ten_aa", "x:1", reconcile.ClearedByOperator, "dec_01J9X3"); !errors.Is(err, reconcile.ErrNotCleared) {
		t.Errorf("error %v; want ErrNotCleared (an operator lift is built by NewReversalCleared only)", err)
	}
}
