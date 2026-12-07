package interpreter_test

// UND-08 (A790, A798; REQ-INT-002, PUS-04; INV-02, EC-E16): the failovers the model service reports for a turn are recorded as PROVIDER_FAILOVER, one event each, in the order they happened,
// BEFORE the gate and the save, and also when every provider failed (then before the rejection). The Record comes first: a failover that cannot be recorded stops the compile
// (ErrRecord) and nothing is saved. They are data for the log: nothing is decided on them (INV-02). All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

type spyFailovers struct {
	c        *calls
	recorded []understanding.Failover
	subjects []interpreter.Subject
	failWith error
}

func (s *spyFailovers) Failover(_ context.Context, sub interpreter.Subject, f understanding.Failover) error {
	s.c.order = append(s.c.order, "failover")
	if s.failWith != nil {
		return s.failWith
	}
	s.recorded = append(s.recorded, f)
	s.subjects = append(s.subjects, sub)
	return nil
}

var twoFailovers = []understanding.Failover{{FromProvider: "alpha", ToProvider: "beta", Reason: "TIMEOUT"}, {FromProvider: "beta", ToProvider: "gamma", Reason: "REFUSED_REPLY"}}

// failoverWorld is newWorld with the optional failover recorder; withRecorder false leaves it out.
func failoverWorld(t *testing.T, out []byte, withRecorder bool) (*world, *spyFailovers) {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	view, err := understanding.NewPackView(raw)
	if err != nil {
		t.Fatal(err)
	}
	gate, err := understanding.NewGate(64<<10, view)
	if err != nil {
		t.Fatal(err)
	}
	c := &calls{}
	w := &world{calls: c, comp: &spyCompiler{c: c, out: understanding.Compiled{IntentObject: out, CanonicalInput: json.RawMessage(`{"synthetic":true}`)}}, rec: &spyRecorder{c: c}, save: &spySaver{c: c}}
	fr := &spyFailovers{c: c}
	cfg := interpreter.Config{Compiler: w.comp, Gate: gate, Recorder: w.rec, Saver: w.save}
	if withRecorder {
		cfg.Failovers = fr
	}
	if w.in, err = interpreter.New(cfg); err != nil {
		t.Fatal(err)
	}
	return w, fr
}

func order(w *world) string { return strings.Join(w.calls.order, ",") }

func TestTheFailoversOfAnAdmittedCompileAreRecordedInOrderBeforeTheSave(t *testing.T) {
	w, fr := failoverWorld(t, proposal(nil), true)
	w.comp.out.Failovers = twoFailovers
	if _, err := w.in.Interpret(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	if got := order(w); got != "compile,failover,failover,save" {
		t.Errorf("calls %s, want the compile, the two failovers in order, then the save", got)
	}
	if !reflect.DeepEqual(fr.recorded, twoFailovers) {
		t.Errorf("recorded %v, want %v", fr.recorded, twoFailovers)
	}
	for _, s := range fr.subjects {
		if s.TenantID != session.TenantID || s.Actor != actor || s.CorrelationID != corr {
			t.Errorf("subject %+v is not the session's tenant, the actor and the turn's correlation", s)
		}
	}
}

func TestTheFailoversAreRecordedBeforeAGateRejectionToo(t *testing.T) {
	w, fr := failoverWorld(t, proposal(func(m map[string]any) { m["status"] = "EXTRACTED" }), true) // a status the gate refuses
	w.comp.out.Failovers = twoFailovers[:1]
	_, err := w.in.Interpret(context.Background(), input())
	var rej *understanding.Rejection
	if !errors.As(err, &rej) {
		t.Fatalf("err %v, want a gate rejection", err)
	}
	if got := order(w); got != "compile,failover,rejected" || len(fr.recorded) != 1 {
		t.Errorf("calls %s, recorded %d; want the failover before the rejection", got, len(fr.recorded))
	}
}

func TestEveryProviderFailingRecordsItsFailoversBeforeTheRejection(t *testing.T) {
	w, fr := failoverWorld(t, nil, true)
	w.comp.err = &understanding.CompileError{Failure: understanding.FailureProviderUnavailable, Failovers: twoFailovers}
	_, err := w.in.Interpret(context.Background(), input())
	var rej *understanding.Rejection
	if !errors.As(err, &rej) || !reflect.DeepEqual(rej.Reasons, []understanding.Reason{understanding.ReasonProviderUnavailable}) {
		t.Fatalf("err %v, want the PROVIDER_UNAVAILABLE rejection", err)
	}
	if got := order(w); got != "compile,failover,failover,rejected" || !reflect.DeepEqual(fr.recorded, twoFailovers) {
		t.Errorf("calls %s, recorded %v; want the failovers, in order, before the rejection", got, fr.recorded)
	}
}

func TestAFailoverThatCannotBeRecordedStopsTheCompileAndSavesNothing(t *testing.T) {
	w, fr := failoverWorld(t, proposal(nil), true)
	w.comp.out.Failovers = twoFailovers
	fr.failWith = errors.New("synthetic: the Record refused")
	if _, err := w.in.Interpret(context.Background(), input()); !errors.Is(err, interpreter.ErrRecord) || len(w.save.saved) != 0 || len(w.rec.rejected) != 0 {
		t.Fatalf("err %v saved %d rejected %d; want ErrRecord and nothing else (EC-E16)", err, len(w.save.saved), len(w.rec.rejected))
	}
	w2, fr2 := failoverWorld(t, nil, true)
	w2.comp.err = &understanding.CompileError{Failure: understanding.FailureProviderUnavailable, Failovers: twoFailovers}
	fr2.failWith = errors.New("synthetic: the Record refused")
	var rej *understanding.Rejection
	if _, err := w2.in.Interpret(context.Background(), input()); !errors.Is(err, interpreter.ErrRecord) || errors.As(err, &rej) || len(w2.rec.rejected) != 0 {
		t.Fatalf("an outage whose failovers cannot be recorded: err %v; want ErrRecord and no rejection", err)
	}
}

func TestWithNoFailoverRecorderTheFailoversAreNotRecordedAndNothingElseChanges(t *testing.T) {
	w, _ := failoverWorld(t, proposal(nil), false)
	w.comp.out.Failovers = twoFailovers
	if _, err := w.in.Interpret(context.Background(), input()); err != nil || order(w) != "compile,save" {
		t.Fatalf("err %v calls %s; want the compile and the save only", err, order(w))
	}
}

func TestACompileWithNoFailoverRecordsNone(t *testing.T) {
	w, fr := failoverWorld(t, proposal(nil), true)
	if _, err := w.in.Interpret(context.Background(), input()); err != nil || len(fr.recorded) != 0 || order(w) != "compile,save" {
		t.Fatalf("err %v calls %s recorded %d; want none", err, order(w), len(fr.recorded))
	}
}
