package intake

// AMB-02 (A803 item 2, A1290; REQ-AMB-004, REQ-AMB-006; INV-16, INV-21, EC-E16): the Writer records a ranking in the transaction of the decision it belongs to, so the set of a question that
// is about to be recorded is not on the Record yet. Its version is the next one of the intent; only a set recorded earlier is looked up. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// clarRanked is a candidate read whose ranking this decision records under clSet.
func clarRanked() TargetCandidates {
	return TargetCandidates{SetID: clSet, Ranked: twoCandidates(), Refs: twoRefs(), Disambiguation: disambiguation(), ReferenceSlot: "counterparty",
		Resolution: &candidaterank.Resolution{State: candidaterank.Ambiguous, AboveFloor: 2}}
}

func TestAMB02ASetTheDecisionItselfRecordsTakesTheNextVersionOfTheIntent(t *testing.T) {
	cf := newClarFacts()
	cf.next, cf.versionErr = 3, errFake // the Record does not hold the set yet: looking it up is an error
	e, rec := clarEval(t, cf, []string{"counterparty"})
	f := newFake()
	f.cands = clarRanked()
	e.svc.Ports.Candidates = f
	res := runT7(t, e)
	if res.Decision.Outcome() != decide.Clarify || res.DecisionID == "" || len(rec.reqs) != 1 {
		t.Fatalf("%s ID %q, %d records; want the CLARIFY recorded", res.Decision.Outcome(), res.DecisionID, len(rec.reqs))
	}
	r := rec.reqs[0]
	if r.Clarification.CandidateSetID != clSet || r.Clarification.CandidateSetVersion != 3 || r.Resolution == nil || r.Resolution.SetID != clSet {
		t.Errorf("clarification %+v, resolution %+v; want version 3 of the set the same request records", r.Clarification, r.Resolution)
	}
	if cf.setCalls != 0 || len(cf.nextArgs) != 1 || cf.nextArgs[0] != t7Tenant+"/"+clCorr+"/"+clSet {
		t.Errorf("looked up %d times, next asked %v; want the next version alone, for the session's tenant, the intent's correlation and the set", cf.setCalls, cf.nextArgs)
	}
}

func TestAMB02ANextVersionThatCannotBeReadIsUnknownUnrecordedAndNamed(t *testing.T) { // INV-16
	for name, tweak := range map[string]func(*clarFacts){
		"the Record cannot be read": func(c *clarFacts) { c.nextErr = errFake },
		"a version below one":       func(c *clarFacts) { c.next = 0 },
	} {
		cf := newClarFacts()
		cf.next = 1
		tweak(cf)
		e, rec := clarEval(t, cf, []string{"counterparty"})
		f := newFake()
		f.cands = clarRanked()
		e.svc.Ports.Candidates = f
		res := runT7(t, e)
		unknownAndUnrecorded(t, name, res, rec)
		if res.FailedBecause != "CLARIFY_FACTS" || res.FailedError == nil {
			t.Errorf("%s: failed because %q (%v); want CLARIFY_FACTS and the error, so the caller's report names it", name, res.FailedBecause, res.FailedError)
		}
	}
}

func TestAMB02AHistoryThatCannotBeCountedIsNamedToo(t *testing.T) {
	cf := newClarFacts()
	cf.askedErr = errFake
	e, rec := clarEval(t, cf, []string{"counterparty"})
	res := runT7(t, e)
	unknownAndUnrecorded(t, "the rounds cannot be counted", res, rec)
	if res.FailedBecause != "CLARIFY_FACTS" || !errors.Is(res.FailedError, errFake) {
		t.Errorf("failed because %q (%v); want CLARIFY_FACTS and the error", res.FailedBecause, res.FailedError)
	}
}

// NextSetVersion makes the package's fake answer the version of a set that is not recorded yet.
func (c *clarFacts) NextSetVersion(_ context.Context, tenantID, correlationID, setID string) (int64, error) {
	c.nextArgs = append(c.nextArgs, tenantID+"/"+correlationID+"/"+setID)
	return c.next, c.nextErr
}
