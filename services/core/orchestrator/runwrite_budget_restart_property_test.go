package orchestrator_test

// RCV-02 (PERD REQ-RCV-003, REQ-RCV-002, REQ-RCV-001; SoT INV-03, INV-07, INV-17, AGENT-07, AGENT-08, AGENT-16; rulings A153, A216, A1432, A1434): the recovery budget across a
// crash and a resume. TestNoSequenceOfDecisionsReceiptsAndVerdictsEverDispatchAKeyTwiceOverTheBudget drives one RunWrite; here the same script is cut by a crash at a drawn
// state change (the Record's append fails, so the stored projection is the last state written), and ResumeWrite continues from that projection with the decision in force.
// The Record (the doubles' spent and executed grants) is the same before and after the crash. Over both runs: (1) at most the adopted limit of dispatches for the key, so a
// third dispatch never happens; (2) no grant is executed twice, so a grant the Record shows as spent is never spent again on a resume; (3) after a dispatch, the next execute
// follows a verdict that is NOT_ACHIEVED or PARTIALLY_ACHIEVED; (4) a resume from RECOVERING or EVALUATING never executes anything (A1434). Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// resumable is every state ResumeWrite continues from (runwrite.go); a crash that leaves any other state is not resumed here.
var resumable = map[orchestrator.State]bool{"PLANNED": true, "EXECUTING": true, "AWAITING_VERIFICATION": true, "RECOVERING": true, "EVALUATING": true}

func TestNoCrashAndResumeEverDispatchAKeyOverTheBudgetOrAGrantTwice(tt *testing.T) {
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
		// The crash: the nth state change is never written. The run stops there; the stored projection is the last state that was.
		w.failAt = rapid.IntRange(1, 4*rounds).Draw(t, "crash at change")
		rec := &recordedExecutor{w: w, first: map[string]orchestrator.ReceiptClass{}}
		_, _ = restartWrite(tt, w, rec).RunWrite(context.Background(), sess, turn)

		stored := orchestrator.State("")
		if n := len(w.changes); n > 0 {
			stored = w.changes[n-1].To
		}
		crashed := len(w.changes)+1 == w.failAt
		inForce, ok := decisionInForce(w)
		resumedFrom := len(w.calls)
		if crashed && resumable[stored] && ok {
			w.failAt = 0
			inv := orchestrator.Investigation{ID: turn.InvestigationID, State: stored, Version: int64(len(w.changes))}
			_, _ = restartWrite(tt, w, rec).ResumeWrite(context.Background(), sess, turn, inv, inForce)
		}

		// (1) at most the adopted limit of dispatches for the key over both runs.
		if len(w.spent) > adopted {
			t.Fatalf("%d dispatches for one key across a crash at change %d (%s); the limit is %d (calls %v)", len(w.spent), w.failAt, stored, adopted, w.calls)
		}
		// (2) a grant the Record shows as spent is never handed to the Executor again, before or after the crash. (A grant voided or refused for the budget leaves no GRANT_SPENT;
		// a resume from PLANNED may hand it over once more, ResumeWrite's documented arrow, and recordedExecutor answers as the Record would.)
		spentBefore := map[string]bool{}
		k := 0
		for _, g := range w.executed {
			if spentBefore[g] {
				t.Fatalf("grant %s handed to the Executor after the Record showed it spent, across a crash in %s: executed %v, spent %v", g, stored, w.executed, w.spent)
			}
			if k < len(w.spent) && w.spent[k] == g {
				spentBefore[g] = true
				k++
			}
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
		// (4) A1434: a resume from RECOVERING or EVALUATING executes nothing, neither the recorded grant nor a new one.
		if stored == "RECOVERING" || stored == "EVALUATING" {
			if n := count(w.calls[resumedFrom:], "execute:"); n != 0 {
				t.Fatalf("a resume from %s executed %d grants (calls %v)", stored, n, w.calls[resumedFrom:])
			}
		}
	})
}

// decisionInForce is the decision the store holds for the run when it crashed: the last ALLOW of a write Trust gave (the one a resume names). With none, nothing is resumed.
func decisionInForce(w *wfakes) (orchestrator.Decision, bool) {
	for i := w.nDecide - 1; i >= 0; i-- {
		d := pick(w.decisions, i)
		if d.Outcome == contracts.EnumsV1DecisionOutcomeALLOW && !d.Read && len(d.GrantIDs) == 1 {
			return d, true
		}
	}
	return orchestrator.Decision{}, false
}

// recordedExecutor is the Executor double with the Record's memory across the crash. A grant the Record shows voided is a replay when it is handed over again (the Execution side's spend:
// "a grant that was already spent or voided ... is a Replay"; executorport answers ErrNotDispatched), and a grant the database refused for the budget is refused again (the
// key's dispatches never go down). Every other hand-over is the wfakes Executor's, so a second execute of a spent grant is recorded in w.executed and fails (2).
type recordedExecutor struct {
	w     *wfakes
	first map[string]orchestrator.ReceiptClass
}

var errReplay = errors.New("synthetic: the grant was already voided (a replay); nothing dispatched")

func (e *recordedExecutor) Execute(ctx context.Context, s orchestrator.Session, grantID string) (orchestrator.Receipt, error) {
	switch e.first[grantID] {
	case orchestrator.ReceiptVoided:
		e.w.calls = append(e.w.calls, "replay:"+grantID)
		return orchestrator.Receipt{}, errReplay
	case orchestrator.ReceiptBudgetSpent:
		e.w.calls = append(e.w.calls, "refused:"+grantID)
		return orchestrator.Receipt{GrantID: grantID, Class: orchestrator.ReceiptBudgetSpent}, nil
	}
	r, err := e.w.Execute(ctx, s, grantID)
	if _, seen := e.first[grantID]; !seen {
		e.first[grantID] = r.Class
	}
	return r, err
}

func restartWrite(t *testing.T, w *wfakes, e *recordedExecutor) *orchestrator.WriteRunner {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: w.fakes, Evidence: w, Trust: w, Explainer: w.fakes, Recorder: w.fakes, Admissions: w.fakes},
		orchestrator.WritePorts{Executor: e, Verifier: w, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
