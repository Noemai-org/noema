package replay

// REC-11 (A830, REQ-AUD-007; INV-12, INV-16): a source that answers another decision than the one asked for is refused, alone and in a set. A hand mutant of the library that
// dropped this guard (the audit of 18 Dec 2026, status/REC-11-replay.md) was not caught by any test; this one catches it. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"testing"
)

func TestASourceThatAnswersAnotherDecisionIsRefused(t *testing.T) {
	src := newSource()
	src.decisions["dec_asked"] = recorded("dec_other", "ALLOW", nil, lookup) // the store answers dec_asked with another decision's record

	if _, err := replayer(t, src).Replay(ctx(t), tenant, "dec_asked"); !errors.Is(err, ErrInput) {
		t.Fatalf("Replay: want ErrInput for a record of another decision, got %v", err)
	}

	cand, err := NewCandidatePolicies(realPack(t), adm{at: t1 + 60}, facts{})
	if err != nil {
		t.Fatal(err)
	}
	pinned := replayer(t, src).Policies
	if rep, err := ReplaySet(ctx(t), src, pinned, cand, tenant, []string{"dec_asked"}); !errors.Is(err, ErrInput) || len(rep.Rows) != 0 {
		t.Fatalf("ReplaySet: want ErrInput and no row, got %v with %d rows", err, len(rep.Rows))
	}
}
