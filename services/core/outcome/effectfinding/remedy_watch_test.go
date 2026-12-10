package effectfinding_test

// OUT-06 slice 3, round 3 (A1147, A1132; REQ-VER-006, REQ-VER-007; INV-37, INV-38): the remedy reaches ACHIEVED late through a FOUND finding of its own effect. The finding's Write then carries the watch
// the composition asked for, to be opened in the finding's transaction; and only then. SYNTHETIC data only (AGENT-25).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func theWatch() *verifier.RemedyWatch {
	h := int64(60)
	win := int64(3600)
	return &verifier.RemedyWatch{DecisionID: "dec_synth1", SlotKey: slotKey, SlotEpoch: 1, GrantID: "grt_synth1", OpensAt: readAt, WindowSeconds: &win,
		FirstRead: &verifier.OriginalRead{CorrelationID: "corr_original1", Answer: "ABSENT_AUTHORITATIVE", Capability: capability, TargetRef: targetRef, AsOf: dispatched, InFlightHorizonSeconds: &h}}
}

// A1147: a FOUND finding that matches the remedy's command is ACHIEVED, and its Write carries the watch.
func TestAFoundFindingThatIsAchievedCarriesTheWatchToTheStore(t *testing.T) {
	r := newRig(t, found(command), nil)
	q := request()
	q.RemedyWatch = theWatch()
	if res, err := r.run(t, q); err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("%+v %v", res, err)
	}
	w := r.oneWrite(t, "a found remedy")
	if w.Watch == nil || w.Watch.DecisionID != "dec_synth1" || *w.Watch.FirstRead != *theWatch().FirstRead {
		t.Errorf("the Write carries the watch %+v, want the one requested", w.Watch)
	}
}

// A1147, A1132: no finding that is not an ACHIEVED verdict carries a watch: an absence, a FOUND of another command, a FOUND of no effect, NOT_YET_KNOWN.
func TestNoFindingButAnAchievedOneCarriesAWatch(t *testing.T) {
	for name, a := range map[string]effectfinding.Answer{
		"an absence":                  absent(dispatched.Add(10 * time.Minute)),
		"a found effect of another":   found("ex.cmd.other"),
		"a found answer of no effect": {Kind: effectverify.Found},
		"not yet known":               {Kind: effectverify.NotYetKnown},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, a, nil)
			q := request()
			q.RemedyWatch = theWatch()
			res, err := r.run(t, q)
			if err != nil || res.Verdict == verifier.Achieved {
				t.Fatalf("%+v %v, want a verdict that is not ACHIEVED", res, err)
			}
			for _, w := range r.st.writes {
				if w.Watch != nil {
					t.Errorf("a %s finding carries the watch %+v", res.Verdict, w.Watch)
				}
			}
		})
	}
	r := newRig(t, found(command), nil)
	if _, err := r.run(t, request()); err != nil {
		t.Fatal(err)
	}
	if w := r.oneWrite(t, "no watch asked"); w.Watch != nil {
		t.Errorf("a finding that asked for no watch carries %+v", w.Watch)
	}
}

// A watch that is not of the slot the finding is about is refused before anything is read or written: the remedy's verdict opens the remedy's own watch only.
func TestAWatchOfAnotherSlotThanTheFindingsIsRefusedBeforeAnyReadOrWrite(t *testing.T) {
	for name, edit := range map[string]func(*verifier.RemedyWatch){
		"another slot key": func(w *verifier.RemedyWatch) { w.SlotKey = "ex.record|rec_other" },
		"another epoch":    func(w *verifier.RemedyWatch) { w.SlotEpoch = 2 },
	} {
		r := newRig(t, found(command), nil)
		q := request()
		q.RemedyWatch = theWatch()
		edit(q.RemedyWatch)
		if res, err := r.run(t, q); !errors.Is(err, effectfinding.ErrRequest) || res != (effectfinding.Result{}) {
			t.Errorf("%s: %+v %v, want ErrRequest and an empty result", name, res, err)
		}
		if len(r.rd.asked) != 0 {
			t.Errorf("%s: the connector was asked", name)
		}
		r.nothingWritten(t, name)
	}
}
