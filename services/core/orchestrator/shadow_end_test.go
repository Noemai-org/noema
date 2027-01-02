package orchestrator_test

// TRU-RELEASE-2c, A2137 (REQ-STM-001, REQ-TRU-017, REQ-AUD-001; INV-03, INV-16; AGENT-07; SoT v1.18 §39): a SHADOW case ends in a defined state, SHADOWED: Trust recorded the decision it would have made,
// nothing was sent, no message to the person was made, and the Record says so. It never ends as an unknown outcome (BLOCKED_UNKNOWN, which re-evaluates and then hands the case to a person). Every identifier
// is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// shadowDecision is what the Trust port hands over for a SHADOW case: the recorded decision's ID, the outcome UNKNOWN (so a consumer that ignores the mark never acts) and the mark.
func shadowDecision() orchestrator.Decision {
	return orchestrator.Decision{ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN, Shadow: true}
}

func TestTheTableHasTheShadowEndAndNothingLeavesIt(t *testing.T) {
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	if !tab.Allowed("EVALUATING", "SHADOWED") {
		t.Fatal("EVALUATING to SHADOWED is not an arrow")
	}
	if got := tab.Exits("SHADOWED"); len(got) != 0 {
		t.Errorf("SHADOWED is left for %v: a case that ended in shadow is over", got)
	}
	into := map[orchestrator.State]bool{}
	for _, s := range tab.States() {
		for _, to := range tab.Exits(s) {
			if to == "SHADOWED" {
				into[s] = true
			}
		}
	}
	if !reflect.DeepEqual(into, map[orchestrator.State]bool{"EVALUATING": true}) {
		t.Errorf("SHADOWED is entered from %v, want from EVALUATING only", into)
	}
}

// A read run that Trust decides in SHADOW ends in SHADOWED: no explanation is asked, no text for the person, no escalation, and the end is recorded before the run returns.
func TestAShadowCaseEndsInShadowedAndNotInAnUnknownOutcome(t *testing.T) {
	f := happy()
	f.decision = shadowDecision()
	res, err := runner(t, f).RunRead(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "SHADOWED"}
	if !reflect.DeepEqual(states(f.changes), want) || res.Investigation.State != "SHADOWED" || res.Answer != "" {
		t.Fatalf("states %v, final %+v, answer %q; want %v, SHADOWED and no answer", states(f.changes), res.Investigation, res.Answer, want)
	}
	for _, c := range f.calls {
		if c == "explain" || c == "record:BLOCKED_UNKNOWN" || c == "record:ESCALATING" || c == "record:ESCALATED" {
			t.Errorf("the run called %q for a shadow case", c)
		}
	}
	if last := f.calls[len(f.calls)-1]; last != "record:SHADOWED" {
		t.Errorf("the last call was %q, want the Record of the end", last)
	}
}

// The mark is the decision's own, so a shadow mark on anything but the held-back UNKNOWN is not an answer a port gives.
func TestAShadowMarkOnADecisionThatActsIsRefused(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"an ALLOW read":     {ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, Read: true, Shadow: true},
		"an ALLOW write":    {ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{"grt_AA11"}, Shadow: true},
		"a CONFIRM":         {ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeCONFIRM, Shadow: true},
		"an ESCALATE":       {ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, Shadow: true},
		"no recorded id":    {Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN, Shadow: true},
		"a grant beside it": {ID: "dec_SHAD01", Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN, Shadow: true, GrantIDs: []string{"grt_AA11"}},
	} {
		f := happy()
		f.decision = d
		res, err := runner(t, f).RunRead(context.Background(), sess, turn)
		if !errors.Is(err, orchestrator.ErrBadPortAnswer) || res.Investigation.State == "SHADOWED" || res.Answer != "" {
			t.Errorf("%s: %+v, %v; want ErrBadPortAnswer and no end in SHADOWED", name, res.Investigation, err)
		}
	}
}

// Crash at each step: a Record that fails at the end leaves the case in EVALUATING and an error, and nothing after the failed append runs; the run again ends in SHADOWED (the end is repeatable).
func TestACrashAtEachStepOfAShadowCaseLeavesTheLastRecordedStateAndTheRunAgainEndsInShadowed(t *testing.T) {
	for n := 1; n <= 3; n++ {
		f := happy()
		f.decision = shadowDecision()
		f.failAt = n
		res, err := runner(t, f).RunRead(context.Background(), sess, turn)
		if !errors.Is(err, orchestrator.ErrRecordFailed) || res.Answer != "" || len(f.changes) != n-1 {
			t.Fatalf("append %d failing: %v, answer %q, %d changes", n, err, res.Answer, len(f.changes))
		}
		if n == 3 && f.calls[len(f.calls)-1] != "record:SHADOWED" {
			t.Errorf("after the failed end the last call was %q: nothing may run after a failed append", f.calls[len(f.calls)-1])
		}
		again := happy()
		again.decision = shadowDecision()
		if res, err := runner(t, again).RunRead(context.Background(), sess, turn); err != nil || res.Investigation.State != "SHADOWED" {
			t.Errorf("the run again: %+v, %v", res.Investigation, err)
		}
	}
}

// Replay: the same turn run twice ends the same way twice, with the same trail and no second effect (the run holds nothing between turns).
func TestAShadowCaseRunTwiceEndsTheSameWayTwice(t *testing.T) {
	a, b := happy(), happy()
	a.decision, b.decision = shadowDecision(), shadowDecision()
	ra, err1 := runner(t, a).RunRead(context.Background(), sess, turn)
	rb, err2 := runner(t, b).RunRead(context.Background(), sess, turn)
	if err1 != nil || err2 != nil || !reflect.DeepEqual(states(a.changes), states(b.changes)) || ra.Investigation != rb.Investigation {
		t.Fatalf("%+v %v / %+v %v", ra.Investigation, err1, rb.Investigation, err2)
	}
}

// The write runner: a SHADOW decision is not a write. No grant exists, nothing is executed or verified, and the case ends in SHADOWED.
func TestAShadowCaseOnTheWritePathEndsInShadowedAndExecutesNothing(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{shadowDecision()}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	if res.Investigation.State != "SHADOWED" || res.Answer != "" || w.nExec != 0 || w.nVerify != 0 || len(w.executed) != 0 {
		t.Fatalf("final %+v, answer %q, %d executes, %d verifies", res.Investigation, res.Answer, w.nExec, w.nVerify)
	}
	if got := states(w.changes); !reflect.DeepEqual(got, []orchestrator.State{"INTERPRETING", "EVALUATING", "SHADOWED"}) {
		t.Errorf("states %v", got)
	}
}

// After an UNKNOWN verdict the runner takes only a handoff or a hold: the earlier write may have taken effect, so a shadow mark there is not an end. It stays a hold for a person (A1432).
func TestAShadowMarkAfterAnUnknownVerdictIsNeverAnEnd(t *testing.T) {
	w := newWfakes()
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptUnknown}}
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictUNKNOWN}
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), shadowDecision()}
	res, _ := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	for _, s := range states(w.changes) {
		if s == "SHADOWED" {
			t.Fatalf("an unknown outcome was closed as SHADOWED: %v (final %+v)", states(w.changes), res.Investigation)
		}
	}
}
