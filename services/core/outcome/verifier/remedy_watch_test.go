package verifier_test

// OUT-06 slice 3, round 3 (A1132, A1147; REQ-VER-007; INV-37): a verification may be asked to open the watch of a remedy. The verifier hands the watch to its store only with an ACHIEVED verdict: for any
// other verdict the request is ignored and the Write carries none, so a store that trusts the Write can never open a watch for a verdict that is not ACHIEVED. SYNTHETIC data only (AGENT-25).

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func theRemedyWatch() *verifier.RemedyWatch {
	h := int64(60)
	win := int64(3600)
	return &verifier.RemedyWatch{DecisionID: "dec_synth1", SlotKey: "ex.record|rec_synth1", SlotEpoch: 2, GrantID: "grt_synth1", OpensAt: t0.Add(time.Minute), WindowSeconds: &win,
		FirstRead: &verifier.OriginalRead{CorrelationID: "corr_original1", Answer: "ABSENT_AUTHORITATIVE", Capability: "ex.cap.write_record", TargetRef: "ex.record:rec_synth1", AsOf: t0, InFlightHorizonSeconds: &h}}
}

// A1132: an ACHIEVED verdict carries the requested watch to the store, unchanged.
func TestAnAchievedVerdictCarriesTheRequestedWatchToTheStore(t *testing.T) {
	w := newWorld(t, func(w *world) { w.req.RemedyWatch = theRemedyWatch() })
	res, wr := w.decided(t)
	want(t, res, verifier.Achieved, verifier.ReasonPredicateTrue)
	if wr.RemedyWatch == nil || *wr.RemedyWatch.FirstRead != *theRemedyWatch().FirstRead || wr.RemedyWatch.DecisionID != "dec_synth1" || wr.RemedyWatch.SlotEpoch != 2 {
		t.Fatalf("the Write carries the watch %+v, want the one requested", wr.RemedyWatch)
	}
}

// A1132: no other verdict carries a watch, however it is asked for; and an ACHIEVED verdict with none asked for carries none.
func TestNoVerdictButAchievedCarriesAWatchToTheStore(t *testing.T) {
	for name, c := range map[string]struct {
		mutate  func(*world)
		verdict verifier.Verdict
	}{
		"NOT_ACHIEVED": {func(w *world) { w.read.byKey, w.read.byTx = []step{complete()}, []step{complete()} }, verifier.NotAchieved},
		"UNKNOWN":      {func(w *world) { w.req.QueryableByKey = false }, verifier.Unknown},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, c.mutate, func(w *world) { w.req.RemedyWatch = theRemedyWatch() })
			res, wr := w.decided(t)
			if res.Verdict != c.verdict {
				t.Fatalf("verdict %s, want %s", res.Verdict, c.verdict)
			}
			if wr.RemedyWatch != nil {
				t.Errorf("a %s verdict carries the watch %+v", res.Verdict, wr.RemedyWatch)
			}
		})
	}
	w := newWorld(t)
	if _, wr := w.decided(t); wr.RemedyWatch != nil {
		t.Errorf("an ACHIEVED verdict that asked for no watch carries %+v", wr.RemedyWatch)
	}
}
