// Command record-anchor runs the anchoring of REC-07 (REQ-AUD-007, REQ-AUD-005, REQ-OPS-003; INV-11, OD-06; A1894, A2020). It has four verbs:
//
//	publish       anchors every tenant's chain head to the write-once store on the configured interval, until it is stopped;
//	publish-once  anchors every tenant's head once and exits;
//	verify        verifies every tenant's chain AND compares it with every stored anchor, and stores the result (record_verification_result);
//	status        reads the stored results and prints, per tenant, the last anchor time, the last result and the state: CURRENT, STALE or UNKNOWN.
//
// Every setting is required and has no default (AGENT-16): the schedule and retry budget are the pack's anchor limits, the store's identities are file-mounted, and a missing or incomplete
// one stops the command before it opens the database or builds a store client. It fabricates nothing, reads no store value from anywhere else, and prints identifiers and enums only: never a
// credential, a store error or event content (AGENT-13). It never repairs a chain. The publisher holds the put-only identity and the verifier the read-only one; neither process reads the other's file.
// See README.md.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
)

func main() {
	d := deps{
		open:        openDatabase,
		openResults: openResultWriter,
		writer: func(s anchor.StoreSettings, clk clock.Clock) (anchor.Putter, error) {
			return anchor.NewS3(anchor.S3Config{Region: s.Region, Bucket: s.Bucket, KeyID: s.KeyID, Secret: s.Secret, Clock: clk})
		},
		reader: func(s anchor.StoreSettings, clk clock.Clock) (anchor.Reader, error) {
			return anchor.NewS3(anchor.S3Config{Region: s.Region, Bucket: s.Bucket, KeyID: s.KeyID, Secret: s.Secret, Clock: clk})
		},
		wait: anchor.Sleep,
		base: func() (context.Context, context.CancelFunc) {
			return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		},
	}
	os.Exit(run(os.Args[1:], os.Getenv, os.ReadFile, os.Stdout, os.Stderr, d, clock.System{}))
}

// maxRunTimeoutS bounds the run timeout setting at one day. It is a bound on the value, not a default.
const maxRunTimeoutS = 24 * 3600
