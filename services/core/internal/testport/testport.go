// Package testport helps a test start a child process on loopback ports (REQ-TST-004; PLT-02; A2381, item 3). Test-only: no production code imports it.
//
// A test that must give a child process a port cannot ask the child to choose one, so it asks the kernel for a free port, closes it and passes the address on. In the gap another process on a
// shared runner can take that port (the ephemeral range is also used for the source port of every outgoing connection), and the child then fails with "address already in use". Retry runs the start
// again with fresh ports when, and only when, the failure is that one.
package testport

import (
	"errors"
	"strings"
)

// ErrInUse is the failure Retry tries again: the child could not bind its address.
var ErrInUse = errors.New("testport: the address is already in use")

// inUseText is what the operating system says in the child's log when a bind fails on a taken port.
const inUseText = "address already in use"

// LogShowsInUse reports whether a child's log shows that it could not bind its address.
func LogShowsInUse(log string) bool { return strings.Contains(log, inUseText) }

// Retry runs try up to attempts times and stops at the first result that is not ErrInUse. try picks fresh ports each time. Any other error is returned at once: only a taken port is worth another go.
func Retry(attempts int, try func() error) error {
	var err error
	for i := 0; i < attempts; i++ {
		if err = try(); !errors.Is(err, ErrInUse) {
			return err
		}
	}
	return err
}
