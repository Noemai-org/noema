package testport

import (
	"errors"
	"fmt"
	"net"
	"syscall"
	"testing"
)

// freeAddr is the pattern the helper exists for: ask for a free port, close it, hand the address on.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// bindOnce stands for the child: it binds the address it is given, and says ErrInUse when the kernel refuses (a real bind, not a stand-in).
func bindOnce(addr string) (net.Listener, error) {
	l, err := net.Listen("tcp", addr)
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("%w: %v", ErrInUse, err)
	}
	return l, err
}

// REQ-TST-004: a port taken between the pick and the child's bind is the flake of noema#1691 and noema#1977. The second attempt, on fresh ports, starts.
func TestAPortTakenAfterThePickIsTriedAgainOnFreshPorts(t *testing.T) {
	taken := freeAddr(t)
	squatter, err := net.Listen("tcp", taken) // takes the port the first pick returned
	if err != nil {
		t.Fatal(err)
	}
	defer squatter.Close()
	picks := 0
	var started net.Listener
	err = Retry(5, func() error {
		picks++
		addr := freeAddr(t)
		if picks == 1 {
			addr = taken // the first pick is the one the squatter took
		}
		l, err := bindOnce(addr)
		if err != nil {
			return err
		}
		started = l
		return nil
	})
	if err != nil {
		t.Fatalf("the start did not survive a taken port: %v", err)
	}
	defer started.Close()
	if picks != 2 {
		t.Fatalf("expected one retry on a fresh port, got %d picks", picks)
	}
}

// A failure that is not a taken port is never tried again: it would hide a real fault.
func TestAnotherFailureIsReturnedAtOnce(t *testing.T) {
	boom := errors.New("the binary is missing")
	calls := 0
	err := Retry(5, func() error { calls++; return boom })
	if !errors.Is(err, boom) || calls != 1 {
		t.Fatalf("expected the error after one call, got %v after %d calls", err, calls)
	}
}

// The attempts are bounded: a port that is always taken ends in ErrInUse, not a loop.
func TestTheAttemptsAreBounded(t *testing.T) {
	calls := 0
	err := Retry(3, func() error { calls++; return ErrInUse })
	if !errors.Is(err, ErrInUse) || calls != 3 {
		t.Fatalf("expected ErrInUse after 3 calls, got %v after %d", err, calls)
	}
}

// The text the child's log carries in CI (noema#1691: cmd/core target; noema#1977: the second stand-in stack).
func TestTheChildLogLinesOfTheTwoFlakesAreRecognised(t *testing.T) {
	for _, line := range []string{
		`2026/12/29 01:58:22 ERROR runtime listener error="listen tcp 127.0.0.1:40889: bind: address already in use"`,
		`2026/12/29 02:40:27 ERROR runtime listener error="listen tcp 127.0.0.1:33335: bind: address already in use"`,
	} {
		if !LogShowsInUse(line) {
			t.Fatalf("not recognised: %s", line)
		}
	}
	if LogShowsInUse(`2026/12/29 02:40:27 ERROR runtime listener error="listen tcp 127.0.0.1:33335: connection refused"`) {
		t.Fatal("another bind error was taken for a taken port")
	}
}
