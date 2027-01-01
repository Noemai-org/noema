package gwsyn_test

import (
	"context"
	"net"
	"testing"
	"time"
)

// PLT-02, noema#1977: the harness picks a free port, closes it and only then lets the ledger bind it, so another process of the same job can take the port in between and the ledger stops with
// "address already in use" (the red of #1977's first head, core/gwsyn TestHandMutantsOfAConnectorAreFailedByTheSuite). A start that meets a taken port must pick new ones and start again;
// it must not fail the suite. REQ-TST-001; AGENT-11. Every value is SYNTHETIC.
func TestTheLedgerStartsAgainOnNewPortsWhenAFreePortWasTakenBeforeItBound(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	picked := 0
	old := listenAddr
	listenAddr = func() (string, error) {
		picked++
		if picked == 1 {
			return taken.Addr().String(), nil // the first pick is a port someone else already holds
		}
		return freeAddr()
	}
	defer func() { listenAddr = old }()

	// The port is held by a listener that never answers, as a process that took it between the pick and the bind may not: a start that waits on it for ever is as wrong as one that fails.
	type result struct {
		st  *stack
		err error
	}
	binary, workDir, dsn := ledger(t), t.TempDir(), database(t)
	done := make(chan result, 1)
	go func() {
		st, err := startStack(context.Background(), binary, workDir, dsn)
		done <- result{st, err}
	}()
	var st *stack
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("the ledger did not start again on new ports after the first pick was taken: %v", r.err)
		}
		st = r.st
	case <-time.After(90 * time.Second):
		t.Fatal("the start did not return in 90 seconds: it waits on a port that another holder took")
	}
	defer st.stop()
	if picked < 3 {
		t.Errorf("picked %d addresses; a second attempt picks two more, so at least 3 are expected", picked)
	}
}
