package orchestrator_test

// RCV-02 (PERD REQ-RCV-003 and REQ-RCV-002; SoT INV-03, INV-07, INV-17, AGENT-07, AGENT-08, AGENT-16; rulings A153, A216, A217): the recovery budget as a property of the write path.
// Whatever Trust decides, whatever each receipt says and whatever each verdict is: (1) the dispatches of one logical key never exceed the adopted limit of 2, so a third dispatch
// never happens; (2) a grant is executed at most once, and every later execute is a NEW grant of a NEW ALLOW; (3) after a dispatch, the next execute follows only a verdict
// that is not ACHIEVED and not UNKNOWN or COMPENSATED (NOT_ACHIEVED or PARTIALLY_ACHIEVED), or a receipt that says nothing was dispatched (voided, budget spent); (4) with the budget
// spent, an allowed write is refused (ErrRecoveryBudgetSpent) and never executed. The doubles are the ones of runwrite_test.go; every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

var (
	everyVerdict = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED, contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictPARTIALLYACHIEVED,
		contracts.EnumsV1VerdictPENDINGEXTERNAL, contracts.EnumsV1VerdictUNKNOWN, contracts.EnumsV1VerdictCOMPENSATED}
	everyReceipt = []orchestrator.ReceiptClass{orchestrator.ReceiptApplied, orchestrator.ReceiptUnknown, orchestrator.ReceiptVoided, orchestrator.ReceiptBudgetSpent, orchestrator.ReceiptSlotHeld}
)

func isRetryVerdict(v contracts.EnumsV1Verdict) bool {
	return v == contracts.EnumsV1VerdictNOTACHIEVED || v == contracts.EnumsV1VerdictPARTIALLYACHIEVED
}

// adopted is the number PERD v1.23 section 30.2 and REQ-RCV-003 adopt (DEC-2026-10-17, OD-P-32): at most 2 dispatches per logical key. It is written here, not read from the code
// under test, so a changed limit fails this test (AGENT-16: an agent never changes it).
const adopted = 2

func TestTheCodesLimitIsTheAdoptedOne(t *testing.T) {
	if orchestrator.PERDMaxDispatchesPerKey != adopted {
		t.Fatalf("PERDMaxDispatchesPerKey is %d; the adopted recovery budget is %d", orchestrator.PERDMaxDispatchesPerKey, adopted)
	}
}

// rounds is how many scripted decisions the property draws: enough to exceed the budget several times over, with every grant of its own ALLOW.
const rounds = 8

func TestNoSequenceOfDecisionsReceiptsAndVerdictsEverDispatchAKeyTwiceOverTheBudget(tt *testing.T) {
	rapid.Check(tt, func(t *rapid.T) {
		w := newWfakes()
		w.decisions, w.receipts, w.verdicts = nil, nil, nil
		for i := 0; i < rounds; i++ {
			g := fmt.Sprintf("grt_%02dAA", i)
			if rapid.IntRange(0, 5).Draw(t, "escalates") == 0 {
				w.decisions = append(w.decisions, orchestrator.Decision{ID: fmt.Sprintf("dec_%02dAA", i), Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"})
			} else {
				w.decisions = append(w.decisions, orchestrator.Decision{ID: fmt.Sprintf("dec_%02dAA", i), Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{g}, IntentRef: "int_AA11"})
			}
			w.receipts = append(w.receipts, orchestrator.Receipt{Class: rapid.SampledFrom(everyReceipt).Draw(t, "receipt")})
			w.verdicts = append(w.verdicts, rapid.SampledFrom(everyVerdict).Draw(t, "verdict"))
		}
		res, err := newWrite(tt, w).RunWrite(context.Background(), sess, turn)

		// (1) at most the adopted limit of dispatches for the key, and no more executes than the voids and the limit allow.
		if len(w.spent) > adopted {
			t.Fatalf("%d dispatches for one key; the limit is %d (calls %v)", len(w.spent), adopted, w.calls)
		}
		if w.nExec > 2*adopted {
			t.Fatalf("%d executes: the run did not stop at the budget (calls %v)", w.nExec, w.calls)
		}
		// (2) a grant is executed at most once.
		seen := map[string]bool{}
		for _, g := range w.executed {
			if seen[g] {
				t.Fatalf("grant %s executed twice: %v", g, w.executed)
			}
			seen[g] = true
		}
		// (3) after a dispatch, the next execute follows a verify of that grant whose verdict is NOT_ACHIEVED or PARTIALLY_ACHIEVED.
		verdictOf := map[string]contracts.EnumsV1Verdict{}
		nv := 0
		var lastDispatched string
		for _, c := range w.calls {
			switch {
			case len(c) > 7 && c[:7] == "verify:":
				verdictOf[c[7:]] = pick(w.verdicts, nv)
				nv++
			case len(c) > 8 && c[:8] == "execute:":
				if lastDispatched != "" && !isRetryVerdict(verdictOf[lastDispatched]) {
					t.Fatalf("grant %s executed after %s, whose verdict was %q (calls %v)", c[8:], lastDispatched, verdictOf[lastDispatched], w.calls)
				}
				lastDispatched = ""
				for _, s := range w.spent {
					if s == c[8:] {
						lastDispatched = c[8:]
					}
				}
			}
		}
		// (4) with the budget spent, an allowed write is refused: the error says so and nothing more is executed (the executes above are the whole story).
		if errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) && res.Investigation.State != "EVALUATING" {
			t.Fatalf("budget refusal in state %s; want EVALUATING", res.Investigation.State)
		}
	})
}
