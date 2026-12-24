package trustport

// EXE-18 (REQ-TRU-010): the adapter hands the Writer what an ESCALATE says of its handoff, for a complete and for an early basis, and refuses a step's mark on any other decision. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestTheAdapterHandsOnWhatAnEscalateSaysOfItsHandoff(t *testing.T) {
	for name, r := range map[string]intake.RecordRequest{"a complete basis": escalateDisposition(t, 1), "an early one": recEarlyEscalate(t, recTurn)} {
		r.HandoffCapabilityID, r.HandoffStepOf = recCap, "dec_01DISP"
		w := &recWriter{res: recGrants(0)}
		if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(w.got) != 1 || w.got[0].HandoffCapabilityID != recCap || w.got[0].HandoffStepOf != "dec_01DISP" || w.got[0].DispositionDecisionID != "" {
			t.Errorf("%s: the writer got %+v", name, w.got)
		}
	}
}

func TestOnlyAnEscalateIsMarkedAsAStepOfAHandoff(t *testing.T) {
	r := recRequest(t, 0)
	r.HandoffStepOf = "dec_01DISP"
	w, b := &recWriter{res: recGrants(0)}, &recBegin{tx: &recTx{}}
	if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 {
		t.Errorf("%v with %d writes, want ErrRecordRequest and none", err, len(w.got))
	}
}
