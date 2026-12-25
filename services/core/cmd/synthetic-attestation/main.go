// Command synthetic-attestation: RED stub (ING-01, A2105). It has the stand-in's names and does nothing, so the tests fail on their assertions. The next commit
// replaces it; it is never a head.
package main

import (
	"io"
	"os"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const privateFile, publicFile = "private.pem", "public.pem"

func main() { _ = run(os.Args[1:], os.Stdout, os.Stderr, clock.System{}) }

func run([]string, io.Writer, io.Writer, clock.Clock) error { return nil }

// SignedMessage is the stub.
func SignedMessage(contracts.AttestationPassV1) ([]byte, error) { return nil, nil }
