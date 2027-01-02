package metrics_test

// UI-08 console rates (REQ-UI-003, REQ-AUD-003; INV-04, AGENT-21; A1903, A2306): the verified resolution rate, the refusal rate, the unknown-outcome rate and the autonomy rate, counted from the facts of the
// ended actions that needed a write. An action whose requirement is not stored is in no denominator; a missing verdict or verdicts that differ is never achieved; the figure is "No data", never a zero, when
// nothing is in the denominator. The handoff rate has no stored source for a verified delivery and stays "No source". Every action below is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/console/metrics"
	"github.com/Noemai-org/noema/services/core/console/read"
)

// withNeeds is facts() with the per-action requirement the Record stores in DECISION_MADE: c1, c2, c3, c4, c5, c6, c8 and c9 needed a write, c7 did not. c1, c4 and c9 were GOVERNED, c2 ASSISTED.
func withNeeds() read.Facts {
	f := facts()
	need := map[string]bool{"inv_c1": true, "inv_c2": true, "inv_c3": true, "inv_c4": true, "inv_c5": true, "inv_c6": true, "inv_c7": false, "inv_c8": true, "inv_c9": true}
	mode := map[string]string{"inv_c1": "GOVERNED", "inv_c2": "ASSISTED", "inv_c4": "GOVERNED", "inv_c9": "GOVERNED"}
	for i := range f.Actions {
		if n, ok := need[f.Actions[i].ID]; ok {
			f.Actions[i].NeedsWrite = b(n)
		}
		if m, ok := mode[f.Actions[i].ID]; ok {
			f.Actions[i].RecordedMode = s(m)
		}
	}
	return f
}

func wantRate(t *testing.T, m map[string]any, num, den int64, path ...string) {
	t.Helper()
	x, ok := at_(m, path...).(map[string]any)
	if !ok || x["status"] != "VALUE" || x["numerator"] != num || x["denominator"] != den {
		t.Errorf("%v: %v, want %d of %d", path, x, num, den)
	}
}

func TestTheRatesAreCountedOverEndedActionsThatNeededAWriteAndOpenOnesAreInNoDenominator(t *testing.T) { // A1903
	a := analytics(t, withNeeds(), metrics.Last7, metrics.Filter{})
	// ended and needed a write: c1, c2, c3, c4, c8, c9 (c5 and c6 are open, c7 needed none)
	wantRate(t, a, 3, 6, "resolution", "verified_resolution_rate") // c1, c2 and c9 ended verified
	wantRate(t, a, 1, 6, "resolution", "refusal_rate")             // c3
	wantRate(t, a, 0, 6, "resolution", "unknown_rate")             // c6 is still open: it is no failure and no unknown
	// ended GOVERNED and needed a write: c1, c4 (a handoff) and c9; the verified ones with no approval and no handoff: c1 and c9
	wantRate(t, a, 2, 3, "autonomy", "autonomy_rate")
	if h := at_(a, "resolution", "handoff_rate").(map[string]any); h["status"] != "NO_SOURCE" || h["why"] == nil {
		t.Errorf("handoff rate: %v", h)
	}
}

func TestAnActionWhoseRequirementIsNotStoredIsInNoDenominatorAndNoDataIsNeverZero(t *testing.T) { // A1903, AGENT-16
	f := withNeeds()
	for i := range f.Actions {
		f.Actions[i].NeedsWrite = nil // the Record of these actions has no answer: unknown is not "no write" and not "a write"
	}
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	for _, p := range [][]string{{"resolution", "verified_resolution_rate"}, {"resolution", "refusal_rate"}, {"resolution", "unknown_rate"}, {"autonomy", "autonomy_rate"}} {
		wantNo2(t, a, p...)
	}
	f = withNeeds()
	f.Actions[2].NeedsWrite = nil // c3, the refused one, is unknown: it leaves the denominator, the rest stand
	wantRate(t, analytics(t, f, metrics.Last7, metrics.Filter{}), 3, 5, "resolution", "verified_resolution_rate")
}

func TestAMissingVerdictAndAnUnsettledOneAreNeverAchievedAndNeverRaiseAnyRate(t *testing.T) { // AGENT-21, INV-04
	f := withNeeds()
	for i := range f.Actions {
		switch f.Actions[i].ID {
		case "inv_c9":
			f.Actions[i].AllAchieved = nil // a receipt that no check ever reached
		case "inv_c1":
			f.Actions[i].VerdictsDiffer = true // the verdict newest by stamp is not the one newest by id: a verifier's clock cannot make an action achieved
		}
	}
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	wantRate(t, a, 1, 6, "resolution", "verified_resolution_rate") // only c2 stands; both stay in the denominator
	wantRate(t, a, 0, 3, "autonomy", "autonomy_rate")
}

func TestAnUnknownLatestVerdictOfAnEndedActionIsTheUnknownRateAndNeverASuccess(t *testing.T) { // AGENT-21
	f := withNeeds()
	for i := range f.Actions {
		if f.Actions[i].ID == "inv_c1" {
			f.Actions[i].AllAchieved, f.Actions[i].LatestUnknown = b(false), b(true)
		}
	}
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	wantRate(t, a, 1, 6, "resolution", "unknown_rate")
	wantRate(t, a, 2, 6, "resolution", "verified_resolution_rate")
	wantRate(t, a, 1, 3, "autonomy", "autonomy_rate")
}

func TestAHandoffOfAnActionTakesItOutOfTheAutonomyNumeratorButNotTheDenominator(t *testing.T) { // A1903 "no approval and no handoff"
	f := withNeeds()
	f.Decisions = append(f.Decisions, read.DecisionFact{ID: "dec_c9h", Correlation: "corr_c9", CreatedAt: tm(25, 7, 6), Outcome: read.HandoffOutcome, PackVersion: s("1.0.0")})
	wantRate(t, analytics(t, f, metrics.Last7, metrics.Filter{}), 1, 3, "autonomy", "autonomy_rate")
}

func TestTheRatesFollowTheFilterLikeWithLikeAndTheRecordedModeAloneMakesAnActionGoverned(t *testing.T) { // A2306
	a := analytics(t, withNeeds(), metrics.Last7, metrics.Filter{Capability: "tst.cap.one"}) // c1, c4, c6, c9 carry the capability; the ended ones are c1, c4 and c9
	wantRate(t, a, 2, 3, "resolution", "verified_resolution_rate")
	f := withNeeds()
	for i := range f.Actions {
		f.Actions[i].RecordedMode = nil // the grant's mode is there, the decision's is not: the action is not counted as GOVERNED
	}
	wantNo2(t, analytics(t, f, metrics.Last7, metrics.Filter{}), "autonomy", "autonomy_rate")
}
