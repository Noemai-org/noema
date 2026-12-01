package interpreter_test

// UND-08 (REQ-INT-002, PUS-04; INV-02, INV-16, AGENT-07): when every provider errors, times out or returns a refused reply, the compile ends REJECTED_AT_GATE with the reason
// PROVIDER_UNAVAILABLE: recorded first as INTENT_REJECTED_AT_GATE, returned as the gate's rejection (the run ends REJECTED_AT_GATE, a safe "try again"), and no intent is saved or guessed.
// A model service that cannot be reached, answers badly or refuses the input is a different failure and stays an unrecorded CompileFailure. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

func TestWhenEveryProviderFailsTheCompileIsRejectedAtTheGateAndRecordedFirst(t *testing.T) {
	w := newWorld(t, nil)
	w.comp.err = &understanding.CompileError{Failure: understanding.FailureProviderUnavailable}
	_, err := w.in.Interpret(context.Background(), input())
	var rej *understanding.Rejection
	if !errors.As(err, &rej) || !reflect.DeepEqual(rej.Reasons, []understanding.Reason{understanding.ReasonProviderUnavailable}) {
		t.Fatalf("err %v, want a gate rejection with the reason PROVIDER_UNAVAILABLE", err)
	}
	if got := strings.Join(w.calls.order, ","); got != "compile,rejected" {
		t.Errorf("calls %s, want the compile and then the recorded rejection, and no save", got)
	}
	if len(w.rec.rejected) != 1 || !reflect.DeepEqual(w.rec.rejected[0], []understanding.Reason{understanding.ReasonProviderUnavailable}) || len(w.save.saved) != 0 {
		t.Errorf("recorded %v, saved %d; want one rejection PROVIDER_UNAVAILABLE and nothing saved", w.rec.rejected, len(w.save.saved))
	}
}

func TestAProviderOutageThatCannotBeRecordedIsAnErrorAndNotAnAnswer(t *testing.T) {
	w := newWorld(t, nil)
	w.comp.err = &understanding.CompileError{Failure: understanding.FailureProviderUnavailable}
	w.rec.failWith = errors.New("synthetic: the Record refused")
	_, err := w.in.Interpret(context.Background(), input())
	var rej *understanding.Rejection
	if !errors.Is(err, interpreter.ErrRecord) || errors.As(err, &rej) {
		t.Fatalf("err %v, want ErrRecord and no rejection (the Record comes first, EC-E16)", err)
	}
}

func TestAnyOtherModelServiceFailureIsNotAProviderOutage(t *testing.T) {
	for _, f := range []understanding.Failure{understanding.FailureInputInvalid, understanding.FailureUnavailable, understanding.FailureMalformed} {
		w := newWorld(t, nil)
		w.comp.err = &understanding.CompileError{Failure: f}
		_, err := w.in.Interpret(context.Background(), input())
		var ce *interpreter.CompileFailure
		var rej *understanding.Rejection
		if !errors.As(err, &ce) || errors.As(err, &rej) || len(w.rec.rejected) != 0 || len(w.save.saved) != 0 {
			t.Errorf("%s: err %v, rejected %d, saved %d; want a CompileFailure and nothing recorded", f, err, len(w.rec.rejected), len(w.save.saved))
		}
	}
}
