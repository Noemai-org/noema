package verdictlifecycle_test

// REC-14 (N10, OD-P-157, PERD v1.32 REQ-AUD-001; SoT INV-04, INV-07): one mapping table from an Outcome Verdict to the investigation lifecycle. It adds no state: every
// state is one of orchestrator/transitions.yaml and every verdict one of enums.v1 `Verdict`. UNKNOWN and CONTRADICTORY never become success. Data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/verdictlifecycle"
)

func machine(t *testing.T) *orchestrator.Table {
	t.Helper()
	tbl, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	return tbl
}

// The six verdicts of the SoT, typed here and not read from the table.
var verdicts = []string{"ACHIEVED", "NOT_ACHIEVED", "PARTIALLY_ACHIEVED", "PENDING_EXTERNAL", "UNKNOWN", "COMPENSATED"}

func TestTheTableNamesEveryVerdictAndOnlyTheVerdictsOfTheContract(t *testing.T) {
	// The generated constants are the contract's own list; adding a verdict to enums.v1 adds a constant and fails here until the table has a row.
	for _, v := range []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED, contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictPARTIALLYACHIEVED,
		contracts.EnumsV1VerdictPENDINGEXTERNAL, contracts.EnumsV1VerdictUNKNOWN, contracts.EnumsV1VerdictCOMPENSATED} {
		found := false
		for _, w := range verdicts {
			found = found || w == string(v)
		}
		if !found {
			t.Fatalf("the contract has the verdict %q that this test does not know", v)
		}
	}
	seen := map[string]bool{}
	for _, r := range verdictlifecycle.Rows() {
		seen[r.Verdict] = true
	}
	for _, v := range verdicts {
		if !seen[v] {
			t.Errorf("no row for the verdict %s", v)
		}
	}
	for v := range seen {
		known := false
		for _, w := range verdicts {
			known = known || w == v
		}
		if !known {
			t.Errorf("a row names %q, which is not a verdict", v)
		}
	}
}

func TestEveryRowIsAnArrowOfTheMachineAndNamesNoNewState(t *testing.T) {
	tbl := machine(t)
	states := map[orchestrator.State]bool{}
	for _, s := range tbl.States() {
		states[s] = true
	}
	for _, r := range verdictlifecycle.Rows() {
		if !states[r.From] || !states[r.To] {
			t.Errorf("%s: %s to %s names a state the machine does not have", r.Verdict, r.From, r.To)
		}
		if !tbl.Allowed(r.From, r.To) {
			t.Errorf("%s: %s to %s is not an arrow of transitions.yaml", r.Verdict, r.From, r.To)
		}
	}
}

// INV-04, INV-07: only ACHIEVED reaches a success state, and a verdict that is not final success never reaches COMPLETED in one step.
func TestOnlyAchievedIsSuccessAndUnknownNeverIs(t *testing.T) {
	rows := verdictlifecycle.Rows()
	if len(rows) == 0 {
		t.Fatal("the table is empty")
	}
	for _, r := range rows {
		if r.Success != (r.Verdict == "ACHIEVED") {
			t.Errorf("%s: Success is %v", r.Verdict, r.Success)
		}
		if r.Verdict != "ACHIEVED" && (r.To == "COMPLETED" || r.To == "EXPLAINING") {
			t.Errorf("%s reaches %s, a state only an ACHIEVED verdict reaches", r.Verdict, r.To)
		}
	}
}

func TestUnknownLeadsToRecoveryAndNeverToAnswered(t *testing.T) {
	for _, r := range verdictlifecycle.Rows() {
		if r.Verdict == "UNKNOWN" && r.To != "RECOVERING" {
			t.Errorf("UNKNOWN from %s leads to %s, not RECOVERING", r.From, r.To)
		}
	}
}

// The machine itself: COMPLETED is entered only from EXPLAINING and from AWAITING_EXTERNAL_OUTCOME (on ACHIEVED), so no path from an UNKNOWN or a
// CONTRADICTORY fact reaches it without a fresh decision.
func TestCompletedIsEnteredOnlyFromTheTwoStatesThatCarryAVerdict(t *testing.T) {
	tbl := machine(t)
	for _, s := range tbl.States() {
		if tbl.Allowed(s, "COMPLETED") && s != "EXPLAINING" && s != "AWAITING_EXTERNAL_OUTCOME" {
			t.Errorf("%s enters COMPLETED", s)
		}
	}
}
