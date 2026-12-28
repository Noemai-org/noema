package orchestrator_test

// REQ-TRU-010, REQ-STM-001, INV-12, AGENT-08 (A2043, A2309): an ESCALATE hands the person over in the console. The handoff is on the Record with Trust's own decision, so the run ends in
// ESCALATING and starts nothing: no workflow, no system write, no second dispatch. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

var escalateOwn = orchestrator.Decision{ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"}

func escalatingWrite(decisions ...orchestrator.Decision) *wfakes {
	w := newWfakes()
	w.decisions = decisions
	return w
}

// An ESCALATE ends both runs in ESCALATING, as the last move on the Record, and dispatches nothing. A decision that names no intent on the write path keeps the evaluation's own.
func TestAnEscalateEndsInEscalatingAndWritesNothing(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"the run's own": escalateOwn, "no intent named": {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE},
	} {
		w := escalatingWrite(d)
		res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		if err != nil || res.Investigation.State != "ESCALATING" || states(w.changes)[len(w.changes)-1] != "ESCALATING" || w.nExec != 0 {
			t.Errorf("write, %s: err %v, state %s, moves %v, executes %d; want ESCALATING last and no dispatch", name, err, res.Investigation.State, states(w.changes), w.nExec)
		}
	}
	f := happy()
	f.decision = escalateOwn
	res, err := rejectRunner(t, f, f).RunRead(context.Background(), sess, turn)
	if err != nil || res.Investigation.State != "ESCALATING" || states(f.changes)[len(f.changes)-1] != "ESCALATING" {
		t.Errorf("read: err %v, state %s, moves %v; want ESCALATING last", err, res.Investigation.State, states(f.changes))
	}
}

// INV-12: a decision of another run's intent, or one with no usable id, is not a recorded handoff of this run: the run ends where the table puts it and says so.
func TestAnEscalateThatIsNotTheRunsOwnIsRefused(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"another intent":             {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_OTHER"},
		"no decision id":             {Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
		"a decision id with a space": {ID: "dec ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_AA11"},
	} {
		w := escalatingWrite(d)
		wres, werr := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		f := happy()
		f.decision = d
		rres, rerr := rejectRunner(t, f, f).RunRead(context.Background(), sess, turn)
		if !errors.Is(werr, orchestrator.ErrHandoffNotOwn) || !errors.Is(rerr, orchestrator.ErrHandoffNotOwn) || w.nExec != 0 || wres.Investigation.State != "ESCALATING" || rres.Investigation.State != "ESCALATING" {
			t.Errorf("%s: write %v in %s, read %v in %s, executes %d; want ErrHandoffNotOwn, ESCALATING and no dispatch", name, werr, wres.Investigation.State, rerr, rres.Investigation.State, w.nExec)
		}
	}
	f := happy()
	f.decision = orchestrator.Decision{ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: "int_OTHER"}
	runs, _ := unresolvedRuns(t, f)
	for kind, run := range runs {
		if res, err := run(); !errors.Is(err, orchestrator.ErrHandoffNotOwn) || res.Investigation.State != "ESCALATING" {
			t.Errorf("an unresolved intent, %s: %v in %s; want ErrHandoffNotOwn", kind, err, res.Investigation.State)
		}
		f.changes, f.calls = nil, nil
	}
}

// AGENT-08: an ESCALATE that Trust reaches after a spent dispatch budget, or after a verdict that was not ACHIEVED, dispatches nothing more; a resumed write ends the same way.
func TestAnEscalateAfterARecoveryDispatchesNothingMore(t *testing.T) {
	for name, set := range map[string]func(*wfakes){
		"a spent dispatch budget": func(w *wfakes) {
			w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptBudgetSpent}}
		},
		"a verdict that was not achieved": func(w *wfakes) { w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED} },
	} {
		w := escalatingWrite(writeDecision("grt_AA11"), escalateOwn)
		set(w)
		res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		if err != nil || res.Investigation.State != "ESCALATING" || w.nExec != 1 {
			t.Errorf("%s: err %v, state %s, executes %d; want ESCALATING and the one dispatch of the first grant", name, err, res.Investigation.State, w.nExec)
		}
	}
	w := escalatingWrite(escalateOwn)
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	w.progress = orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_VERIFICATION"}
	res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22"))
	if err != nil || res.Investigation.State != "ESCALATING" || w.nExec != 0 {
		t.Fatalf("resumed: err %v, state %s, executes %d; want ESCALATING and no dispatch", err, res.Investigation.State, w.nExec)
	}
}
