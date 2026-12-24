package main

// A1401 (GW1; REQ-OBS-001, AGENT-13): the governed gate says, in names and codes only, which branch answered. It changes no answer. Every value is SYNTHETIC.

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func branchOf(t *testing.T, g *governedGate, q intake.GovernedQuery) (string, intake.GovernedAnswer) {
	t.Helper()
	var said []string
	g.report = func(branch, _ string) { said = append(said, branch) }
	a, err := g.Evaluate(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(said) != 1 {
		t.Fatalf("want one branch said, got %v", said)
	}
	return said[0], a
}

func TestTheGovernedGateSaysWhichBranchAnswered(t *testing.T) {
	m := fakeMeter{used: 0, limit: 500000000, declared: true}
	g := govGateDeclaring(t, m)
	unit := g.limits.Limits.Unit
	for _, c := range []struct {
		name, want string
		q          intake.GovernedQuery
	}{
		{"no magnitude", "step_magnitude_below_one", govQuery("REJECTED_CONFIRMED", 0, unit)},
		{"no step magnitude", "no_step_magnitude", func() intake.GovernedQuery {
			q := govQuery("REJECTED_CONFIRMED", 250000, unit)
			q.Step.Magnitude = nil
			return q
		}()},
		{"another unit", "step_unit_not_the_limits_unit", govQuery("REJECTED_CONFIRMED", 250000, "XXX")},
		{"no sealed original", "no_original_ref_or_watch", func() intake.GovernedQuery {
			q := govQuery("REJECTED_CONFIRMED", 250000, unit)
			q.Original = nil
			return q
		}()},
		{"no original ref", "no_original_ref_or_watch", func() intake.GovernedQuery {
			q := govQuery("REJECTED_CONFIRMED", 250000, unit)
			q.Original.Ref = nil
			return q
		}()},
		{"finality stated empty", "decided:stated_finality_empty", func() intake.GovernedQuery {
			q := govQuery("REJECTED_CONFIRMED", 250000, unit)
			q.Original.Ref.Finality = ""
			return q
		}()},
		{"eligible", "decided:eligible", govQuery("REJECTED_CONFIRMED", 250000, unit)},
		{"rejected", "decided:reject", govQuery("SUCCESS_CONFIRMED", 250000, unit)},
	} {
		got, _ := branchOf(t, g, c.q)
		if got != c.want {
			t.Errorf("%s: said %q, want %q", c.name, got, c.want)
		}
		if strings.ContainsAny(got, "0123456789") {
			t.Errorf("%s: the branch carries a digit: %q", c.name, got)
		}
	}
}

func TestSayingTheBranchChangesNoAnswer(t *testing.T) {
	m := fakeMeter{used: 0, limit: 500000000, declared: true}
	quiet, loud := govGateDeclaring(t, m), govGateDeclaring(t, m)
	loud.report = func(string, string) {}
	unit := quiet.limits.Limits.Unit
	for _, class := range []string{"REJECTED_CONFIRMED", "SUCCESS_CONFIRMED", "CONTRADICTORY_STATE", "NO_SUCH_CLASS"} {
		a, _ := quiet.Evaluate(context.Background(), govQuery(class, 250000, unit))
		b, _ := loud.Evaluate(context.Background(), govQuery(class, 250000, unit))
		if a != b {
			t.Errorf("%s: %+v vs %+v", class, a, b)
		}
	}
	if _, err := quiet.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", 250000, unit)); err != nil {
		t.Fatal(err)
	}
	_ = finality.Eligible
}
