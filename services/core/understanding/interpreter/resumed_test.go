package interpreter_test

// INP-01, slice 4 as ruled by A816 (interim, relayed; REQ-INP-004, REQ-AUD-001; EC-E16, AGENT-13): the follow-up's INVESTIGATION_RESUMED is appended INSIDE the save transaction, like
// CLARIFICATION_ANSWERED (A795 item 3): the Interpreter hands a follow-up to the Saver's SaveResuming, which appends the resume, then INTENT_ADMITTED, then the row. A first turn is saved
// by Save; a follow-up refused at the gate is saved by neither; a Saver that cannot record the resume does not save a follow-up (it is never saved without its event). No database here: spies.
// All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

func TestAFollowUpIsSavedThroughSaveResumingAndNotThroughSave(t *testing.T) {
	w := newWorld(t, proposal(nil))
	in := input()
	in.Prior = withPrior(t, 2)
	if _, err := w.in.Interpret(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if got := w.calls.order; len(got) != 2 || got[0] != "compile" || got[1] != "save_resuming" {
		t.Errorf("calls %v, want compile then save_resuming alone (the resume is inside the save)", got)
	}
	if len(w.save.saved) != 1 || w.save.resuming != 1 || w.save.actor[0] != actor {
		t.Errorf("saved %d, through SaveResuming %d, actor %v; want one, through SaveResuming, as %s", len(w.save.saved), w.save.resuming, w.save.actor, actor)
	}
}

func TestAFirstTurnIsSavedThroughSaveAndRecordsNoResume(t *testing.T) {
	w := newWorld(t, proposal(nil))
	if _, err := w.in.Interpret(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	if got := w.calls.order; len(got) != 2 || got[1] != "save" || w.save.resuming != 0 {
		t.Errorf("calls %v, through SaveResuming %d; want compile, save and no resume", got, w.save.resuming)
	}
}

func TestAFollowUpWhoseSaveFailsIsReportedAsASaveFailureAndNothingStands(t *testing.T) {
	w := newWorld(t, proposal(nil))
	w.save.err = errors.New("synthetic: the Record refused the resume")
	in := input()
	in.Prior = withPrior(t, 1)
	if _, err := w.in.Interpret(context.Background(), in); !errors.Is(err, interpreter.ErrSave) {
		t.Errorf("err %v, want ErrSave", err)
	}
}

func TestAFollowUpRefusedAtTheGateIsSavedByNeitherPath(t *testing.T) {
	w := newWorld(t, proposal(func(m map[string]any) { m["intent_node"] = "fin.not.a.node" }))
	in := input()
	in.Prior = withPrior(t, 1)
	var rej *understanding.Rejection
	if _, err := w.in.Interpret(context.Background(), in); !errors.As(err, &rej) {
		t.Fatalf("err %v, want a rejection", err)
	}
	if len(w.save.saved) != 0 {
		t.Errorf("a refused follow-up was saved %d times", len(w.save.saved))
	}
}

// plainSaver has Save only: it cannot record a resume.
type plainSaver struct{ saved int }

func (s *plainSaver) Save(_ context.Context, _ string, _ intentstore.Admitted) (intentstore.Ref, error) {
	s.saved++
	return intentstore.Ref{}, nil
}

func TestAFollowUpIsNeverSavedByASaverThatCannotRecordItsResume(t *testing.T) {
	w := newWorld(t, proposal(nil))
	ps := &plainSaver{}
	in, err := interpreter.New(interpreter.Config{Compiler: w.comp, Gate: mustGate(t), Recorder: w.rec, Saver: ps})
	if err != nil {
		t.Fatal(err)
	}
	req := input()
	req.Prior = withPrior(t, 1)
	if _, err := in.Interpret(context.Background(), req); !errors.Is(err, interpreter.ErrSave) {
		t.Errorf("err %v, want ErrSave", err)
	}
	if ps.saved != 0 {
		t.Errorf("a follow-up was saved %d times without its resume event", ps.saved)
	}
}
