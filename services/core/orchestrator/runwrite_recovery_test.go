package orchestrator_test

// RCV-06 (rulings A1432, A1434, A1437; REQ-RCV-001, REQ-RCV-003, REQ-STM-001; INV-07, INV-17, INV-21, AGENT-08; SYNTHETIC): an UNKNOWN verdict no longer stops the
// run. It goes AWAITING_VERIFICATION, RECOVERING, EVALUATING by the existing arrows and Trust decides again under a fresh snapshot, as after NOT_ACHIEVED. The runner never
// dispatches the first grant again. What Trust answers for a governed write whose earlier dispatch is unresolved (a governed ESCALATE, A1437) is the gate's work, tested in
// cmd/core; here Trust's answer is scripted. A crash that leaves the investigation in RECOVERING or EVALUATING resumes there (gap 3) and reaches the same end.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func governedEscalate() orchestrator.Decision {
	d := escalateOwn
	d.Governed = true
	return d
}

// A1432: UNKNOWN continues like NOT_ACHIEVED. Trust is asked again on a fresh snapshot; a governed ESCALATE ends the run in ESCALATING with no error, no second
// dispatch and no escalation workflow (A1405).
func TestA1432AnUnknownVerdictGoesBackToTrustUnderAFreshSnapshot(t *testing.T) {
	w := escalatingWrite(writeDecision("grt_AA11"), governedEscalate())
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictUNKNOWN}
	e := &escPort{}
	res, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).RunWrite(context.Background(), sess, turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("err %v, final %s; want no error and ESCALATING", err, res.Investigation.State)
	}
	if w.nExec != 1 || w.nDecide != 2 || len(e.reqs) != 0 {
		t.Fatalf("executes %d, decisions %d, escalation starts %d; want 1, 2, 0", w.nExec, w.nDecide, len(e.reqs))
	}
	if len(w.snapshots) != 2 || w.snapshots[0] == w.snapshots[1] {
		t.Errorf("snapshots %v: the second decision must be on a fresh snapshot", w.snapshots)
	}
	if !containsInOrder(states(w.changes), "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING", "ESCALATING") {
		t.Errorf("states %v: want AWAITING_VERIFICATION, RECOVERING, EVALUATING, ESCALATING", states(w.changes))
	}
}

// A1435: COMPENSATED keeps its stop (the verifier never produces it; no rule is added for it here).
func TestA1435ACompensatedVerdictStillStopsInRecovering(t *testing.T) {
	w := newWfakes()
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictCOMPENSATED}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if !errors.Is(err, orchestrator.ErrCompensated) || res.Investigation.State != "RECOVERING" || w.nExec != 1 || w.nDecide != 1 {
		t.Fatalf("err %v, final %s, executes %d, decisions %d; want ErrCompensated, RECOVERING, 1, 1", err, res.Investigation.State, w.nExec, w.nDecide)
	}
}

// A1434 (gap 3): a crash in RECOVERING or EVALUATING resumes there. RECOVERING takes the existing arrow to EVALUATING; both then ask Trust, which decides on a fresh
// snapshot. Nothing is executed or verified again, and the recorded grant is never handed to the Executor.
func TestA1434AResumeFromRecoveringOrEvaluatingAsksTrustAndNeverDispatches(t *testing.T) {
	for _, st := range []orchestrator.State{"RECOVERING", "EVALUATING"} {
		t.Run(string(st), func(t *testing.T) {
			w := escalatingWrite(governedEscalate())
			w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictUNKNOWN}
			e := &escPort{}
			inv := orchestrator.Investigation{ID: turn.InvestigationID, State: st, Version: 7}
			res, err := writeRunnerWith(t, w, e, &queuePort{queue: testQueue}).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11"))
			if err != nil || res.Investigation.State != "ESCALATING" {
				t.Fatalf("err %v, final %s; want no error and ESCALATING", err, res.Investigation.State)
			}
			// From RECOVERING the verdict is read once more by key (a read); from EVALUATING nothing is verified.
			want, verifies := []orchestrator.State{"EVALUATING", "ESCALATING"}, 1
			if st == "EVALUATING" {
				want, verifies = want[1:], 0
			}
			if w.nExec != 0 || w.nVerify != verifies || w.nDecide != 1 || len(e.reqs) != 0 {
				t.Fatalf("executes %d, verifies %d, decisions %d, starts %d; want 0, %d, 1, 0", w.nExec, w.nVerify, w.nDecide, len(e.reqs), verifies)
			}
			if got := states(w.changes); !equalStates(got, want) {
				t.Errorf("states %v; want %v", got, want)
			}
		})
	}
}

// A1434 (gap 3): a resumed evaluation does not know the verdict it recovers from, so it takes the safer reading of an UNKNOWN one. A new ALLOW from Trust is never executed: the run stops
// in EVALUATING with ErrOutcomeUnknown and the new grant is never handed to the Executor (it expires by TTL). The recorded grant's dispatches are still read from the Record.
func TestA1434AResumedEvaluationNeverExecutesANewWrite(t *testing.T) {
	for _, st := range []orchestrator.State{"RECOVERING", "EVALUATING"} {
		t.Run(string(st), func(t *testing.T) {
			w := escalatingWrite(writeDecision("grt_BB22"))
			w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
			inv := orchestrator.Investigation{ID: turn.InvestigationID, State: st, Version: 7}
			res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11"))
			if !errors.Is(err, orchestrator.ErrOutcomeUnknown) || res.Investigation.State != "EVALUATING" || w.nExec != 0 || w.nDecide != 1 {
				t.Fatalf("err %v, final %s, executes %d, decisions %d; want ErrOutcomeUnknown, EVALUATING, 0, 1", err, res.Investigation.State, w.nExec, w.nDecide)
			}
			if count(w.calls, "journal:grt_AA11") == 0 {
				t.Errorf("calls %v: want the recorded grant's dispatches read from the Journal", w.calls)
			}
		})
	}
}

// A1435 with A1434 (gap 3): a resume from RECOVERING whose verdict, read again by key, is COMPENSATED keeps the stop: no move, no decision, no dispatch.
func TestA1435AResumeFromRecoveringKeepsTheCompensatedStop(t *testing.T) {
	w := escalatingWrite(writeDecision("grt_BB22"))
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictCOMPENSATED}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "RECOVERING", Version: 7}
	res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11"))
	if !errors.Is(err, orchestrator.ErrCompensated) || res.Investigation.State != "RECOVERING" || w.nExec != 0 || w.nDecide != 0 || len(w.changes) != 0 {
		t.Fatalf("err %v, final %s, executes %d, decisions %d, moves %d; want ErrCompensated, RECOVERING, 0, 0, 0", err, res.Investigation.State, w.nExec, w.nDecide, len(w.changes))
	}
}

func equalStates(a, b []orchestrator.State) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A1432 with REQ-STM-002 and AGENT-08 (the safer reading, AGENT-20): after an UNKNOWN verdict the runner takes only a handoff or a hold. A new write, a read that would complete, a
// confirmation or a rejection stops the run in EVALUATING with ErrOutcomeUnknown: the new grant is never handed to the Executor and the unknown outcome is never closed.
func TestA1432AfterAnUnknownVerdictNoNewWriteOrCloseIsTaken(t *testing.T) {
	read := orchestrator.Decision{ID: "dec_BB22", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, Read: true, IntentRef: "int_AA11"}
	for name, d := range map[string]orchestrator.Decision{
		"a new write": writeDecision("grt_BB22"),
		"a read":      read,
		"a reject":    {ID: "dec_BB22", Outcome: contracts.EnumsV1DecisionOutcomeREJECT, IntentRef: "int_AA11"},
		"a confirm":   {ID: "dec_BB22", Outcome: contracts.EnumsV1DecisionOutcomeCONFIRM, IntentRef: "int_AA11"},
	} {
		t.Run(name, func(t *testing.T) {
			w := escalatingWrite(writeDecision("grt_AA11"), d)
			w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictUNKNOWN}
			res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			if !errors.Is(err, orchestrator.ErrOutcomeUnknown) || res.Investigation.State != "EVALUATING" || w.nExec != 1 || count(w.calls, "explain") != 0 {
				t.Fatalf("err %v, final %s, executes %d, explanations %d; want ErrOutcomeUnknown, EVALUATING, 1, 0", err, res.Investigation.State, w.nExec, count(w.calls, "explain"))
			}
		})
	}
}
