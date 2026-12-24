// Command synthetic-operator-idp stands in, on the benchmark's stack only, for the identity provider of the operators (BEN-42; REQ-SEC-001, REQ-TRU-010; INV-12; A2021).
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	issuer     = "bench-operator-idp"
	kid        = "bench-operator-k1"
	subject    = "op_synthetic_bench"
	privateDir = "operator"
	publicDir  = "operator-keys"
)

func main() {
	self, err := os.Executable()
	if err == nil {
		err = run(os.Args[1:], filepath.Dir(self), os.Stdout, clock.System{})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "synthetic-operator-idp:", err)
		os.Exit(1)
	}
}

func run([]string, string, io.Writer, clock.Clock) error { return errors.New("not built") }
