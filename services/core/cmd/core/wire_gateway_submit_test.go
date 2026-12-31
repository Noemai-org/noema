package main

// BEN-39 P6b (REQ-INP-003; INV-07; SR2's surviving mutant on noema#1589): submit has its own closed check and its own in-flight check, apart from Start's. Start checks isClosed() first, so a
// Start test cannot tell whether submit's check is there. These tests call submit itself. All values are SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func submitJob(key string, run func(context.Context) error) startJob {
	return startJob{key: key, session: orchestrator.Session{TenantID: tenA}, turn: orchestrator.Turn{InvestigationID: invA}, do: run}
}

// A job handed over after the shutdown began is refused with ErrStartClosed and never runs; it does not reach the closed queue.
func TestSubmitRefusesAJobAfterTheShutdownBegan(t *testing.T) {
	s := newStarter(t, cfg(1, 2), &fakeStarter{created: true}, &fakeRunner{}, &failures{})
	ran := false
	s.Shutdown()
	if err := s.submit(submitJob(tenA+"/recev_AAA1", func(context.Context) error { ran = true; return nil })); !errors.Is(err, ErrStartClosed) {
		t.Fatalf("submit after the shutdown: %v, want ErrStartClosed", err)
	}
	if ran {
		t.Fatal("a job handed over after the shutdown ran")
	}
}

// The same key handed over twice while it is in flight runs once: the second submit is taken, with no error.
func TestSubmitTakesAKeyThatIsInFlightWithoutRunningItTwice(t *testing.T) {
	r := &fakeRunner{}
	s := newStarter(t, cfg(1, 2), &fakeStarter{created: true}, r, &failures{})
	block, started, runs := make(chan struct{}), make(chan struct{}, 2), make(chan struct{}, 2)
	job := submitJob(tenA+"/recev_AAA2", func(context.Context) error {
		runs <- struct{}{}
		started <- struct{}{}
		<-block
		return nil
	})
	if err := s.submit(job); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := s.submit(job); err != nil {
		t.Fatalf("the second submit of an in-flight key: %v, want nil", err)
	}
	close(block)
	s.Shutdown()
	if n := len(runs); n != 1 {
		t.Fatalf("the job ran %d times, want once", n)
	}
}
