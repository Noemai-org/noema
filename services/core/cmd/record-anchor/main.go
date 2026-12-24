// Command record-anchor runs the anchoring of REC-07 (REQ-AUD-007; INV-11, OD-06; A1894, A2020). STUB: red commit.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// runner is the verifier as the command uses it.
type runner interface {
	Run(ctx context.Context) (verify.Report, error)
}

// database is the login's view of the Record: the heads to anchor, a verifier, and the stored results.
type database interface {
	anchor.Heads
	verifier(a verify.Alerts, m verify.Metrics, anchors verify.AnchorChecker, clk clock.Clock) runner
	results() anchorstatus.Source
}

type deps struct {
	open   func(ctx context.Context, dsn string) (database, func(), error)
	writer func(anchor.StoreSettings, clock.Clock) (anchor.Putter, error)
	reader func(anchor.StoreSettings, clock.Clock) (anchor.Reader, error)
	wait   func(ctx context.Context, d time.Duration) error
	base   func() (context.Context, context.CancelFunc)
}

func run(args []string, env func(string) string, readFile func(string) ([]byte, error), out, errw io.Writer, d deps, clk clock.Clock) int {
	return 2
}

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.ReadFile, os.Stdout, os.Stderr, deps{}, clock.System{}))
}

// The settings, all required, none with a default. Files are file-mounted; the values in them are never printed.
const (
	envDSNFile      = "NOEMA_RECORD_ANCHOR_DSN_FILE"
	envWriterFile   = "NOEMA_ANCHOR_WRITER_FILE"
	envVerifierFile = "NOEMA_ANCHOR_VERIFIER_FILE"
	envLimitsFile   = "NOEMA_ANCHOR_LIMITS_FILE"
	envPackID       = "NOEMA_ANCHOR_PACK_ID"
	envRunTimeout   = "NOEMA_RECORD_ANCHOR_RUN_TIMEOUT_S"
)

// openDatabase connects as the restricted login. STUB: red commit.
func openDatabase(ctx context.Context, dsn string) (database, func(), error) {
	return nil, nil, errors.New("record-anchor: not built")
}
